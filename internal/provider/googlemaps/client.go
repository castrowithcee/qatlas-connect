package googlemaps

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/ratelimit"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// apiRoot is the only origin a connection may name: the key belongs to this one service, so a second
// configured origin could only be a mistake or an exfiltration route. The other origins are fixed constants.
const apiRoot = "https://places.googleapis.com"

// addressValidationRoot is the second fixed origin: Address Validation API is a separate Google service that
// accepts the same key. Only the Address Validation tools use it, through postTo.
const addressValidationRoot = "https://addressvalidation.googleapis.com"

const addressValidationHost = "addressvalidation.googleapis.com"

// weatherRoot is the third fixed origin: Weather API is a separate Google service that accepts the same key.
// Only the weather tools use it, through getFrom.
const weatherRoot = "https://weather.googleapis.com"

const weatherHost = "weather.googleapis.com"

// airQualityRoot is the fourth fixed origin: Air Quality API is a separate Google service that accepts the same
// key. Only the Air Quality tools use it, through postTo.
const airQualityRoot = "https://airquality.googleapis.com"

const airQualityHost = "airquality.googleapis.com"

// pollenRoot is the fifth fixed origin: Pollen API is a separate Google service that accepts the same key.
// Only the pollen tool uses it, through getFrom.
const pollenRoot = "https://pollen.googleapis.com"

const pollenHost = "pollen.googleapis.com"

// solarRoot is the sixth fixed origin: Solar API is a separate Google service that accepts the same key. Only
// the solar tools use it, through getFrom.
const solarRoot = "https://solar.googleapis.com"

const solarHost = "solar.googleapis.com"

// routesRoot is the seventh fixed origin: Routes API is a separate Google service that accepts the same key.
// Only the route tools use it, through postTo and postListTo.
const routesRoot = "https://routes.googleapis.com"

const routesHost = "routes.googleapis.com"

// roadsRoot is the eighth fixed origin: Roads API is a separate Google service that accepts the same key. Only
// the road tools use it, through getKeyedFrom, because its documentation names the key as a query parameter only.
const roadsRoot = "https://roads.googleapis.com"

const roadsHost = "roads.googleapis.com"

// areaInsightsRoot is the ninth fixed origin: Places Aggregate API is a separate Google service that accepts the
// same key. Only the area insights tool uses it, through postTo.
const areaInsightsRoot = "https://areainsights.googleapis.com"

const areaInsightsHost = "areainsights.googleapis.com"

// geolocationRoot is the tenth fixed origin: Geolocation API lives on the shared Google APIs host. Only the
// fixed geolocate path below it is reachable, through postKeyedTo; no argument or configuration reaches another
// path of that host.
const geolocationRoot = "https://www.googleapis.com"

const geolocationHost = "www.googleapis.com"

// aerialViewRoot is the eleventh fixed origin: Aerial View API is a separate Google service that accepts the same
// key. Only the video tools use it, through getFrom and postTo.
const aerialViewRoot = "https://aerialview.googleapis.com"

const aerialViewHost = "aerialview.googleapis.com"

// Bounds of one request. The timeout stays below the 60 seconds an invoke may take, so a slow answer ends
// as a timeout of this provider and not as a cancelled call.
const (
	maxResponseBytes = 2 << 20
	defaultTimeout   = 30 * time.Second
)

// minInterval is the spacing of two requests of one key. It is a cautious start of this provider, not a
// documented limit: the quota of a project is set in its Cloud console.
const minInterval = 250 * time.Millisecond

// maxHold bounds how long a Retry-After wait may delay the next request of this process.
const maxHold = time.Minute

// userAgent names Qatlas honestly.
const userAgent = "qatlas-connect"

// limiters holds the spacing of every key this process has used.
var limiters = ratelimit.NewRegistry(minInterval)

// transport carries every request. A nil value is the provider core's transport; the package's own tests
// replace it with a local test server.
var transport http.RoundTripper

// Client binds one API key to the rate limit that key shares.
type Client struct {
	key     string
	http    *http.Client
	limiter *ratelimit.Limiter
	// redirectInvalid makes a 3xx answer an invalid response instead of a provider error. A media request
	// asks for JSON only, so a redirect there means Google ignored that and the answer cannot be used.
	redirectInvalid bool
	// uncertain is appended to a failure that leaves open whether Google acted on a request. A tool that
	// changes something at Google sets it on its own copy of the client; a read leaves it empty.
	uncertain string
}

// checkConnection refuses what no request may start from: no connection, a base URL other than the official
// origin, and any target. The messages never quote the value.
func checkConnection(resolved *config.Resolved) error {
	switch {
	case resolved == nil:
		return failure("open", "no connection was selected")
	case !isAPIRoot(resolved.BaseURL):
		return failure("open", "a Google Maps service must use the official API origin "+apiRoot)
	case len(provider.TargetsOf(resolved)) > 0:
		return failure("open", "a Google Maps connection takes no target")
	}
	return nil
}

// isAPIRoot reports whether a configured base URL names the official origin. An empty value and a trailing
// slash are the only variations a configuration may carry.
func isAPIRoot(raw string) bool {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	return trimmed == "" || trimmed == apiRoot
}

// Open checks the connection and resolves its key. Anything wrong with the connection itself ends before
// the key is read. The key is registered with the redactor at once.
func Open(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor) (*Client, error) {
	return open(ctx, resolved, secrets, red, nil)
}

func open(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
	lim *ratelimit.Limiter) (*Client, error) {
	if err := checkConnection(resolved); err != nil {
		return nil, err
	}
	if secrets == nil {
		return nil, failure("open", "no credential resolver was configured")
	}
	value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, roleKey)
	if err != nil {
		return nil, err
	}
	if !provider.ValidHeaderToken(value.Secret) {
		return nil, &provider.Error{Class: provider.ClassAuth, Op: "open", Message: "the Google Maps API key is unusable"}
	}
	if red != nil {
		red.Add(value.Secret)
	}
	if lim == nil {
		lim = limiters.For(value.Secret)
	}
	return &Client{key: value.Secret, http: provider.NoRedirectClient(defaultTimeout, transport, provider.TrustOf(value)), limiter: lim}, nil
}

// get sends one GET request, once, and decodes a JSON object answer. path is below the API root and query is
// encoded into the URL; neither ever holds the key. The key and the field mask travel as headers only.
func (c *Client) get(ctx context.Context, op, path string, query url.Values, mask string) (map[string]any, error) {
	return c.getFrom(ctx, apiRoot, op, path, query, mask)
}

// getFrom is get for one of the fixed origins. root is always one of the package constants, never text of a
// caller.
func (c *Client) getFrom(ctx context.Context, root, op, path string, query url.Values, mask string) (map[string]any, error) {
	endpoint := root + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, failure(op, "the request could not be built")
	}
	return c.send(ctx, op, req, mask)
}

// post sends one POST request, once, with a JSON object body and decodes a JSON object answer. path is a fixed
// path below the API root. The body is built by the tool from checked arguments and never from caller text;
// like the URL it never holds the key.
func (c *Client) post(ctx context.Context, op, path string, body map[string]any, mask string) (map[string]any, error) {
	return c.postTo(ctx, apiRoot, op, path, body, mask)
}

// postTo is post for one of the fixed origins. root is always one of the package constants, never text of a
// caller.
func (c *Client) postTo(ctx context.Context, root, op, path string, body map[string]any, mask string) (map[string]any, error) {
	req, err := postRequest(ctx, root+path, body)
	if err != nil {
		return nil, failure(op, "the request could not be built")
	}
	return c.send(ctx, op, req, mask)
}

// postListTo is postTo for an answer that is a JSON array, such as the elements of a route matrix. The array is
// read whole within maxResponseBytes, so a cut or unfinished array is an invalid response.
func (c *Client) postListTo(ctx context.Context, root, op, path string, body map[string]any, mask string) ([]any, error) {
	req, err := postRequest(ctx, root+path, body)
	if err != nil {
		return nil, failure(op, "the request could not be built")
	}
	var out []any
	if err := c.exchange(ctx, op, req, mask, &out); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, c.unsure(provider.InvalidResponse(op, "Google returned an invalid response"))
	}
	return out, nil
}

func postRequest(ctx context.Context, endpoint string, body map[string]any) (*http.Request, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

// unsure marks a failure whose outcome at Google is open, when the client belongs to a tool that changes
// something. The hint is added once.
func (c *Client) unsure(failed *provider.Error) *provider.Error {
	if c.uncertain != "" && !strings.HasSuffix(failed.Message, c.uncertain) {
		failed.Message += c.uncertain
	}
	return failed
}

// getKeyedFrom sends one GET request, once, to a fixed origin whose documentation names the key as a query
// parameter only, and decodes a JSON object answer. Like geocode, it keeps the URL inside this function: Go's
// url.Error would quote it, and every error built here omits it. query holds checked arguments only.
func (c *Client) getKeyedFrom(ctx context.Context, root, op, path string, query url.Values) (map[string]any, error) {
	query.Set("key", c.key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, root+path+"?"+query.Encode(), nil)
	if err != nil {
		return nil, failure(op, "the request could not be built")
	}
	var out map[string]any
	if err := c.exchangeAs(ctx, op, req, "", false, &out); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, c.unsure(provider.InvalidResponse(op, "Google returned an invalid response"))
	}
	return out, nil
}

// postKeyedTo is getKeyedFrom for a POST whose documentation names the key as a query parameter only. The key
// is appended to the URL here and the URL never leaves this function. body is built by the tool from checked
// arguments.
func (c *Client) postKeyedTo(ctx context.Context, root, op, path string, body map[string]any) (map[string]any, error) {
	req, err := postRequest(ctx, root+path+"?"+url.Values{"key": {c.key}}.Encode(), body)
	if err != nil {
		return nil, failure(op, "the request could not be built")
	}
	var out map[string]any
	if err := c.exchangeAs(ctx, op, req, "", false, &out); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, c.unsure(provider.InvalidResponse(op, "Google returned an invalid response"))
	}
	return out, nil
}

// send is exchange for a JSON object answer.
func (c *Client) send(ctx context.Context, op string, req *http.Request, mask string) (map[string]any, error) {
	var out map[string]any
	if err := c.exchange(ctx, op, req, mask, &out); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, c.unsure(provider.InvalidResponse(op, "Google returned an invalid response"))
	}
	return out, nil
}

// exchange adds the key and, when the request has one, the field mask as headers, waits for the rate slot,
// sends the request once, and decodes the JSON answer into out.
func (c *Client) exchange(ctx context.Context, op string, req *http.Request, mask string, out any) error {
	return c.exchangeAs(ctx, op, req, mask, true, out)
}

// exchangeAs is exchange; keyHeader false leaves the key to the query that the caller built.
func (c *Client) exchangeAs(ctx context.Context, op string, req *http.Request, mask string, keyHeader bool,
	out any) error {
	if keyHeader {
		req.Header.Set("X-Goog-Api-Key", c.key)
	}
	if mask != "" {
		// Autocomplete and photo media take no field mask.
		req.Header.Set("X-Goog-FieldMask", mask)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)

	if err := c.limiter.Wait(ctx); err != nil {
		return provider.Waited(op, "Google", err)
	}
	response, err := c.http.Do(req)
	if err != nil {
		failed := provider.Transport(op, "Google", err)
		if failed.MayHaveArrived() {
			failed = c.unsure(failed)
		}
		return failed
	}
	defer response.Body.Close()
	if c.redirectInvalid && response.StatusCode >= 300 && response.StatusCode < 400 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<10))
		return c.unsure(provider.InvalidResponse(op, "Google answered with a redirect although the request asked "+
			"for JSON; Qatlas Connect does not follow it"))
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		body := provider.ReadErrorBody(response.Body)
		if response.StatusCode == http.StatusTooManyRequests {
			// A missing or unusable Retry-After still means the key sent too much; the next call waits, and
			// nothing repeats this one.
			c.limiter.HoldFor(min(max(provider.RetryAfter(response.Header), time.Second), maxHold))
		}
		failed := googleError(op, response.StatusCode, body)
		if req.URL.Host == addressValidationHost && failed.Class == provider.ClassPermission {
			failed.Message = "Google refused the key for the Address Validation API; check that the API is enabled " +
				"in the key's project, that the project has a billing account, and the key's restrictions"
		}
		if req.URL.Host == weatherHost {
			switch failed.Class {
			case provider.ClassPermission:
				failed.Message = "Google refused the key for the Weather API; check that the API is enabled in the " +
					"key's project, that the project has a billing account, and the key's restrictions"
			case provider.ClassNotFound:
				failed.Message = "Google has no weather data for this location; it may be outside the coverage of the Weather API"
			case provider.ClassInvalidResponse:
				failed.Message = "Google rejected the weather request (HTTP " + itoa(response.StatusCode) + "); the " +
					"location may be outside the coverage of the Weather API, or the API may have changed"
			}
		}
		if req.URL.Host == airQualityHost {
			failed = airQualityError(failed, response.StatusCode)
		}
		if req.URL.Host == pollenHost {
			switch failed.Class {
			case provider.ClassPermission:
				failed.Message = "Google refused the key for the Pollen API; check that the API is enabled in the " +
					"key's project, that the project has a billing account, and the key's restrictions"
			case provider.ClassNotFound:
				failed.Message = "Google has no pollen data for this location; it may be outside the coverage of the Pollen API"
			case provider.ClassInvalidResponse:
				failed.Message = "Google rejected the pollen request (HTTP " + itoa(response.StatusCode) + "); the " +
					"location may be outside the coverage of the Pollen API, or the API may have changed"
			}
		}
		if req.URL.Host == solarHost {
			failed = solarError(failed, response.StatusCode)
		}
		if req.URL.Host == routesHost {
			failed = routesError(failed, response.StatusCode)
		}
		if req.URL.Host == roadsHost {
			failed = roadsError(failed, response.StatusCode)
		}
		if req.URL.Host == areaInsightsHost {
			failed = areaInsightsError(failed, response.StatusCode)
		}
		if req.URL.Host == geolocationHost {
			failed = geolocationError(failed, response.StatusCode, body)
		}
		if req.URL.Host == aerialViewHost {
			failed = aerialViewError(failed, response.StatusCode)
		}
		if response.StatusCode >= 300 && (response.StatusCode < 400 || response.StatusCode >= 500) {
			failed = c.unsure(failed)
		}
		return failed
	}
	if mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type")); err != nil ||
		mediaType != "application/json" {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<10))
		return c.unsure(provider.InvalidResponse(op, "Google returned an answer that is not JSON"))
	}
	if failed := provider.ReadJSON(op, "Google", response.Body, maxResponseBytes, out); failed != nil {
		return c.unsure(failed)
	}
	return nil
}

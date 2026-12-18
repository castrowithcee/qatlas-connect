package dav

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-kit/ratelimit"
)

const (
	methodPropfind = "PROPFIND"
	methodReport   = "REPORT"
	methodGet      = http.MethodGet
	methodPut      = http.MethodPut
	methodDelete   = http.MethodDelete
)

// HomeFunc finds the home set of the calendars or of the address books, as path segments.
type HomeFunc func(ctx context.Context, op string, calendars bool) ([]string, error)

// Client sends the requests of one connection to one DAV server. Every field is set by the provider that
// opens it; the HTTP client must not follow a redirect it was not meant to, since it carries the credential.
type Client struct {
	Server Server
	// Auth is the complete Authorization header value.
	Auth    string
	HTTP    *http.Client
	Limiter *ratelimit.Limiter
	// Status maps a failed HTTP status to an error. It never reads a body.
	Status func(op string, status int) error
	// Identity names the bound account in messages, for example "this account".
	Identity string
	Scope    Scope
	// Discover finds a home set; nil runs the standard chain through the current-user-principal.
	Discover HomeFunc
	// Base is the path of the address a generic server was named by, as segments.
	Base []string

	homes map[bool][]string
}

// Home finds the home set of the calendars or of the address books.
func (c *Client) Home(ctx context.Context, op string, calendars bool) ([]string, error) {
	if c.Discover == nil {
		return c.PrincipalHome(ctx, op, calendars)
	}
	// A discovery of its own may take several requests, so one client asks only once for each kind.
	if home, ok := c.homes[calendars]; ok {
		return home, nil
	}
	home, err := c.Discover(ctx, op, calendars)
	if err == nil {
		if c.homes == nil {
			c.homes = map[bool][]string{}
		}
		c.homes[calendars] = home
	}
	return home, err
}

// PrincipalHome runs the standard chain: the principal of the root, then its home set property.
func (c *Client) PrincipalHome(ctx context.Context, op string, calendars bool) ([]string, error) {
	property, body := PropBookHome, AddressbookHomeBody
	if calendars {
		property, body = PropCalHome, CalendarHomeBody
	}
	principal, err := c.DiscoverPrincipal(ctx, op)
	if err != nil {
		return nil, err
	}
	resources, err := c.propfind(ctx, op, principal, "0", body)
	if err != nil {
		return nil, err
	}
	return c.SingleLink(op, resources, property)
}

// DiscoverPrincipal runs the first discovery step and returns the segments of the principal.
func (c *Client) DiscoverPrincipal(ctx context.Context, op string) ([]string, error) {
	resources, err := c.propfind(ctx, op, nil, "0", PrincipalBody)
	if err != nil {
		return nil, err
	}
	return c.SingleLink(op, resources, PropPrincipal)
}

// SingleLink reads the one location a discovery property must carry.
func (c *Client) SingleLink(op string, resources []Resource, property xml.Name) ([]string, error) {
	var hrefs []string
	for i := range resources {
		if c.Failure(&resources[i], op) != nil {
			continue
		}
		hrefs = append(hrefs, resources[i].Links[property]...)
	}
	if len(hrefs) != 1 {
		return nil, provider.InvalidResponse(op, c.Server.subject()+" did not name exactly one location during discovery")
	}
	segments, err := c.Server.Segments(op, hrefs[0])
	if err != nil {
		return nil, err
	}
	if len(segments) == 0 {
		return nil, provider.InvalidResponse(op, c.Server.subject()+" named the root as a discovery location")
	}
	return segments, nil
}

// Failure reports why a resource carries no usable data.
func (c *Client) Failure(r *Resource, op string) error {
	if code, ok := StatusCodeOf(r.Status); ok && (code < 200 || code >= 300) {
		return c.Status(op, code)
	}
	if !r.Read {
		return provider.InvalidResponse(op, c.Server.subject()+" answered without readable properties for this node")
	}
	return nil
}

// request is the single read path; writes go through mutate. The method is one of the read constants and
// never comes from an argument. The path comes from the fixed root or from segments that Segments or
// ValidCollectionID already validated; a collection path ends in a slash, an object path does not. A response
// other than wantStatus is mapped to a class, its body goes to Original apart from the message, and a body beyond
// limit is refused.
func (c *Client) request(ctx context.Context, op, method string, segments []string, collection bool,
	depth, body string, wantStatus, limit int) ([]byte, http.Header, error) {
	req, err := c.newRequest(ctx, op, method, c.Server.Origin+pathOf(segments, collection), depth, body)
	if err != nil {
		return nil, nil, err
	}
	response, err := c.HTTP.Do(req)
	if err != nil {
		return nil, nil, provider.Transport(op, c.Server.subject(), err)
	}
	defer response.Body.Close()
	if response.StatusCode != wantStatus {
		return nil, nil, c.statusBody(op, response)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, int64(limit)+1))
	if err != nil || len(data) > limit {
		return nil, nil, provider.InvalidResponse(op, "the "+c.Server.Name+" response could not be read within the size limit")
	}
	return data, response.Header, nil
}

// newRequest builds one read request to target and waits for the rate limit first; it carries the
// credential, so only a caller that vetted target may use it.
func (c *Client) newRequest(ctx context.Context, op, method, target, depth, body string) (*http.Request, error) {
	if err := c.Limiter.Wait(ctx); err != nil {
		return nil, provider.Waited(op, c.Server.subject(), err)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, strings.NewReader(body))
	if err != nil {
		return nil, provider.Fail(op, "the request could not be built")
	}
	req.ContentLength = int64(len(body))
	req.Header.Set("Authorization", c.Auth)
	if body != "" {
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	}
	if method == methodGet {
		req.Header.Set("Accept", "text/calendar, text/vcard")
	} else {
		req.Header.Set("Accept", "application/xml")
		req.Header.Set("Depth", depth)
	}
	return req, nil
}

// pathOf escapes validated segments into a request path; a collection path ends in a slash.
func pathOf(segments []string, collection bool) string {
	if len(segments) == 0 {
		return "/"
	}
	escaped := make([]string, len(segments))
	for i, segment := range segments {
		escaped[i] = url.PathEscape(segment)
	}
	path := "/" + strings.Join(escaped, "/")
	if collection {
		path += "/"
	}
	return path
}

// propfind sends a fixed PROPFIND body to a collection path and reads the multi-status answer.
func (c *Client) propfind(ctx context.Context, op string, segments []string, depth, body string) ([]Resource, error) {
	data, _, err := c.request(ctx, op, methodPropfind, segments, true, depth, body, http.StatusMultiStatus,
		MaxResponseBytes)
	if err != nil {
		return nil, err
	}
	resources, err := c.Server.ParseMultiStatus(op, data)
	if err != nil {
		return nil, err
	}
	if len(resources) == 0 {
		return nil, provider.InvalidResponse(op, c.Server.subject()+" answered without a single node")
	}
	return resources, nil
}

// statusBody maps a failed response; its body goes to Original, never into the message.
func (c *Client) statusBody(op string, response *http.Response) error {
	failure := c.Status(op, response.StatusCode)
	withOriginal(failure, response)
	return failure
}

// withOriginal attaches the answer of the service to a provider error.
func withOriginal(err error, response *http.Response) {
	var providerErr *provider.Error
	if errors.As(err, &providerErr) {
		providerErr.Original = ErrorOriginal(response.StatusCode, response.Body)
	}
}

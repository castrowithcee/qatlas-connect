package matomo

import (
	"encoding/json"
	"net/url"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// maxClientHints bounds the encoded Client Hints in bytes; what a browser reports is a few hundred.
const maxClientHints = 2048

const trackingClientSchema = `"cookiesSupported":{"type":"boolean"},` +
	`"clientHints":{"type":"object","minProperties":1,"maxProperties":20}`

func trackingClientArguments() []capability.Argument {
	return []capability.Argument{
		{Name: "cookiesSupported", Description: "True tells Matomo that the visitor's client supports cookies (cookie=1)"},
		{Name: "clientHints", Description: "User-Agent Client Hints of the visitor's browser as an object, such as " +
			"platform, platformVersion, model, mobile, and fullVersionList; sent as JSON (uadata) of at most 2048 bytes " +
			"and adds to what Matomo detects from userAgent (Matomo 4.12.0 or newer)"},
	}
}

// trackingClient holds the arguments that describe the visitor's client.
type trackingClient struct {
	CookiesSupported *bool `json:"cookiesSupported"`
	// Raw members keep every value as the caller wrote it.
	ClientHints map[string]json.RawMessage `json:"clientHints"`
}

func (c *trackingClient) store(form url.Values) error {
	if c.CookiesSupported != nil && *c.CookiesSupported {
		form.Set("cookie", "1")
	}
	if c.ClientHints == nil {
		return nil
	}
	data, err := json.Marshal(c.ClientHints)
	if err != nil || len(c.ClientHints) == 0 || len(c.ClientHints) > 20 || len(data) > maxClientHints {
		return invalidArgument("clientHints must be an object of 1 to 20 members and at most 2048 bytes as JSON")
	}
	form.Set("uadata", string(data))
	return nil
}

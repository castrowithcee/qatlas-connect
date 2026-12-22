package github

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"unicode/utf8"
)

// Masking of the headers and payloads of webhook deliveries. They are untrusted data and often hold
// credentials: an authorization header, a signature derived from the secret. Target addresses go through
// provider.MaskAddressKeepingBareKeys.

const (
	webhookHeaderLimit  = 50
	webhookHeaderValue  = 200
	webhookPayloadLimit = 2000
)

// webhookSecretHeader reports whether a header name can carry a credential, or a value derived from one.
func webhookSecretHeader(name string) bool {
	name = strings.ToLower(name)
	for _, part := range []string{"authorization", "cookie", "token", "secret", "signature", "api-key", "apikey",
		"password", "credential", "session"} {
		if strings.Contains(name, part) {
			return true
		}
	}
	return false
}

// WebhookHeaders is the bounded header set of one delivery side. Omitted counts the headers left out for
// their name or for the bound.
type WebhookHeaders struct {
	Headers map[string]string `json:"headers,omitempty"`
	Omitted int               `json:"headers_omitted,omitempty"`
}

// WebhookPayload is the cut text of a delivery payload.
type WebhookPayload struct {
	Payload   string `json:"payload,omitempty"`
	Truncated bool   `json:"payload_truncated,omitempty"`
}

// WebhookDeliverySide is the request or the response of one delivery: bounded headers without any that can
// carry a credential, and the payload as cut text. Both are untrusted data.
type WebhookDeliverySide struct {
	WebhookHeaders
	WebhookPayload
}

// webhookSideRaw is the request or the response of a delivery as GitHub sends it. The request payload is an
// object, the response payload a string; both are taken as raw JSON.
type webhookSideRaw struct {
	Headers json.RawMessage `json:"headers"`
	Payload json.RawMessage `json:"payload"`
}

// view bounds one delivery side, or reports false for a member of another shape.
func (s *webhookSideRaw) view() (*WebhookDeliverySide, bool) {
	if s == nil {
		return nil, true
	}
	side := &WebhookDeliverySide{}
	if len(bytes.TrimSpace(s.Headers)) > 0 && !bytes.Equal(bytes.TrimSpace(s.Headers), []byte("null")) {
		var headers map[string]any
		if json.Unmarshal(s.Headers, &headers) != nil {
			return nil, false
		}
		names := make([]string, 0, len(headers))
		for name := range headers {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			value, isText := headers[name].(string)
			if !isText || webhookSecretHeader(name) || len(side.Headers) >= webhookHeaderLimit ||
				utf8.RuneCountInString(name) > projectionNameLimit {
				side.Omitted++
				continue
			}
			if side.Headers == nil {
				side.Headers = map[string]string{}
			}
			text, _ := cleanText(&value, webhookHeaderValue, false)
			clean, _ := cleanText(&name, projectionNameLimit, false)
			side.Headers[*clean] = *text
		}
	}
	payload := bytes.TrimSpace(s.Payload)
	if len(payload) > 0 && !bytes.Equal(payload, []byte("null")) {
		var text string
		if payload[0] == '"' {
			if json.Unmarshal(payload, &text) != nil {
				return nil, false
			}
		} else {
			var compact bytes.Buffer
			if json.Compact(&compact, payload) != nil {
				return nil, false
			}
			text = compact.String()
		}
		cleaned, cut := cleanText(&text, webhookPayloadLimit, false)
		side.Payload, side.Truncated = *cleaned, cut
	}
	return side, true
}

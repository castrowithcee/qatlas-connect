package provider

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	addressLimit         = 200
	maskedAddressSegment = "***"
)

// addressPathWords are the only path segments shown as sent: common route words of webhook receivers.
// Every other segment is replaced, since a token in the path has no fixed shape and a short lowercase token
// would pass any shape test.
var addressPathWords = map[string]bool{"api": true, "hook": true, "hooks": true, "webhook": true, "webhooks": true,
	"github": true, "github-webhook": true, "services": true, "incoming": true, "integration": true,
	"integrations": true, "events": true, "event": true, "callback": true, "notify": true, "trigger": true,
	"triggers": true, "v1": true, "v2": true, "v3": true}

var addressQueryKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,39}$`)

// MaskAddress returns a web address that may carry a credential, such as the target of a webhook or the
// source of a data feed, with userinfo removed, every path segment but a common route word and every query
// value and every query key without a value replaced, and the fragment dropped, cut to a bound. masked reports
// whether anything was replaced or the address could not be read; an unreadable address is never passed on.
// Nothing here fetches it.
func MaskAddress(raw string) (text string, masked, cut bool) {
	return maskAddress(raw, false)
}

// MaskAddressKeepingBareKeys is MaskAddress that shows a query key without a value as sent.
func MaskAddressKeepingBareKeys(raw string) (text string, masked, cut bool) {
	return maskAddress(raw, true)
}

func maskAddress(raw string, keepBareKeys bool) (text string, masked, cut bool) {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return "[unreadable address]", true, false
	}
	var b strings.Builder
	b.WriteString(parsed.Scheme + "://")
	if parsed.User != nil {
		b.WriteString(maskedAddressSegment + "@")
		masked = true
	}
	b.WriteString(cleanHost(parsed.Host))
	if parsed.Fragment != "" {
		masked = true
	}
	path, pathMasked := maskPath(parsed.EscapedPath())
	b.WriteString(path)
	masked = masked || pathMasked
	if parsed.RawQuery != "" {
		masked = true
		b.WriteString("?" + maskQuery(parsed.RawQuery, keepBareKeys))
	}
	text = b.String()
	if runes := []rune(text); len(runes) > addressLimit {
		text, cut = string(runes[:addressLimit]), true
	}
	return text, masked, cut
}

func maskPath(path string) (string, bool) {
	masked := false
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		if segment != "" && !addressPathWords[segment] {
			segments[i] = maskedAddressSegment
			masked = true
		}
	}
	return strings.Join(segments, "/"), masked
}

func maskQuery(query string, keepBareKeys bool) string {
	pairs := strings.Split(query, "&")
	for i, pair := range pairs {
		key, value, hasValue := strings.Cut(pair, "=")
		// A padded token such as TOKEN== reads as a key with an empty value.
		bare := strings.Trim(value, "=") == ""
		if !addressQueryKey.MatchString(key) || (bare && !keepBareKeys) {
			key = maskedAddressSegment
		}
		pairs[i] = key
		if hasValue {
			pairs[i] += "=" + maskedAddressSegment
		}
	}
	return strings.Join(pairs, "&")
}

func cleanHost(host string) string {
	if utf8.RuneCountInString(host) > 100 {
		return maskedAddressSegment
	}
	return host
}

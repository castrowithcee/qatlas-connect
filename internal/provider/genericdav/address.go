package genericdav

import (
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

// errAddress is the one reason given for an unusable base URL; it never quotes the value.
var errAddress = errors.New("a DAV connection needs a base URL of the form https://HOST[/PATH], without user, " +
	"query, or fragment, and a path without . or .. segments or encoded separators")

// parseAddress splits the base URL into the origin, with the host in lower case and without the port 443, and
// the segments of its path. The address names the server and where discovery starts; it carries no
// credential. The error quotes no part of the value.
func parseAddress(raw string) (string, []string, error) {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.Opaque != "" ||
		strings.ContainsAny(raw, "?#\\ ") {
		return "", nil, errAddress
	}
	origin, ok := originOf(parsed)
	if !ok {
		return "", nil, errAddress
	}
	path := parsed.EscapedPath()
	if path == "" {
		path = "/"
	}
	segments, err := dav.Server{Name: "address", Origin: origin}.Segments("open", path)
	if err != nil {
		return "", nil, errAddress
	}
	return origin, segments, nil
}

// originOf is the origin with the host in lower case and without the port 443; the port must be a number.
func originOf(parsed *url.URL) (string, bool) {
	host := strings.ToLower(parsed.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port := parsed.Port(); port != "" && port != "443" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return "", false
		}
		host += ":" + port
	}
	return "https://" + host, true
}

func validBaseURL(raw string) error {
	_, _, err := parseAddress(raw)
	return err
}

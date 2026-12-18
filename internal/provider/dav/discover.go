package dav

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// maxRedirects bounds the redirects one discovery request follows.
const maxRedirects = 5

// absentStatus lists the answers that mean "nothing here to discover", after which discovery tries the next
// location. Every other failing status ends discovery.
var absentStatus = map[int]bool{
	http.StatusBadRequest: true, http.StatusForbidden: true, http.StatusNotFound: true,
	http.StatusMethodNotAllowed: true, http.StatusGone: true, http.StatusNotImplemented: true,
}

var redirectStatus = map[int]bool{301: true, 302: true, 303: true, 307: true, 308: true}

// FindHome discovers the home set of the calendars or of the address books of a server named by address:
// the current-user-principal and the home set at the address, else the same below /.well-known. It is the
// Discover function of a generic server. The first address a home set names counts; the others are only
// checked for the host. Redirects are followed only here, and only to https on the same host and port.
func (c *Client) FindHome(ctx context.Context, op string, calendars bool) ([]string, error) {
	wellKnown, noun := "carddav", "address books"
	if calendars {
		wellKnown, noun = "caldav", "calendars"
	}
	principalSeen := false
	// The well-known address is requested as written, without the slash of a collection.
	for _, from := range [][]string{c.Base, {".well-known", wellKnown}} {
		home, principal, err := c.chain(ctx, op, calendars, from, len(from) == 2 && from[0] == ".well-known")
		if err != nil {
			return nil, err
		}
		if home != nil {
			return home, nil
		}
		principalSeen = principalSeen || principal
	}
	if principalSeen {
		return nil, &provider.Error{Class: provider.ClassNoService, Op: op, Message: "the server offers no " + noun}
	}
	return nil, &provider.Error{Class: provider.ClassNoService, Op: op,
		Message: "the server offers no calendar or contact service at this address"}
}

// chain runs principal and home set discovery from one location; home is nil when either is missing.
func (c *Client) chain(ctx context.Context, op string, calendars bool, from []string, exact bool) (home []string,
	principal bool, err error) {
	property, body := PropBookHome, AddressbookHomeBody
	if calendars {
		property, body = PropCalHome, CalendarHomeBody
	}
	at, found, err := c.link(ctx, op, from, !exact, PrincipalBody, PropPrincipal)
	if err != nil || !found {
		return nil, false, err
	}
	home, _, err = c.link(ctx, op, at, true, body, property)
	return home, true, err
}

// link asks one location for one location property; found is false when the server has none to give.
func (c *Client) link(ctx context.Context, op string, at []string, collection bool, body string,
	property xml.Name) ([]string, bool, error) {
	status, data, err := c.probe(ctx, op, at, collection, body)
	if err != nil || status != http.StatusMultiStatus {
		return nil, false, err
	}
	resources, err := c.Server.ParseMultiStatus(op, data)
	if err != nil {
		return nil, false, err
	}
	var first []string
	named := false
	for i := range resources {
		if c.Failure(&resources[i], op) != nil {
			continue
		}
		for _, href := range resources[i].Links[property] {
			segments, err := c.Server.Segments(op, href)
			if err != nil {
				return nil, false, err
			}
			if !named {
				first, named = segments, true
			}
		}
	}
	if named && len(first) == 0 {
		return nil, false, provider.InvalidResponse(op, c.Server.subject()+" named the root as a discovery location")
	}
	return first, named, nil
}

// probe sends one discovery PROPFIND and follows a redirect itself, since the HTTP client would turn the
// method into a GET. It returns the status of a final answer that is not a failure to stop at; only a
// 207 carries a body.
func (c *Client) probe(ctx context.Context, op string, segments []string, collection bool, body string) (int, []byte, error) {
	target := c.Server.Origin + pathOf(segments, collection)
	for hops := 0; ; hops++ {
		status, location, data, err := c.probeOnce(ctx, op, target, body)
		if err != nil || !redirectStatus[status] {
			return status, data, err
		}
		if hops == maxRedirects {
			return 0, nil, provider.Fail(op, "the server redirected too many times")
		}
		next, usable, err := c.redirectTarget(op, target, location)
		if err != nil || !usable {
			return status, nil, err
		}
		target = next
	}
}

func (c *Client) probeOnce(ctx context.Context, op, target, body string) (int, string, []byte, error) {
	req, err := c.newRequest(ctx, op, methodPropfind, target, "0", body)
	if err != nil {
		return 0, "", nil, err
	}
	response, err := c.HTTP.Do(req)
	if err != nil {
		return 0, "", nil, provider.Transport(op, c.Server.subject(), err)
	}
	defer response.Body.Close()
	status := response.StatusCode
	switch {
	case redirectStatus[status]:
		return status, response.Header.Get("Location"), nil, nil
	case status == http.StatusMultiStatus:
		data, err := io.ReadAll(io.LimitReader(response.Body, MaxResponseBytes+1))
		if err != nil || len(data) > MaxResponseBytes {
			return 0, "", nil, provider.InvalidResponse(op,
				"the "+c.Server.Name+" response could not be read within the size limit")
		}
		return status, "", data, nil
	case status < 300 || absentStatus[status]:
		return status, "", nil, nil
	}
	return 0, "", nil, c.statusBody(op, response)
}

// redirectTarget resolves a Location against the request it answers. One that leaves the server or https ends
// discovery before the next request. One on the server that no DAV service has, such as a login page with a
// query, is not usable and means that there is nothing to discover here.
func (c *Client) redirectTarget(op, from, location string) (target string, usable bool, err error) {
	base, err := url.Parse(from)
	if err != nil || location == "" {
		return "", false, nil
	}
	next, err := base.Parse(location)
	if err != nil {
		return "", false, nil
	}
	if !c.Server.onOrigin(next) {
		return "", false, c.Server.foreign(op)
	}
	next.Fragment = ""
	segments, err := c.Server.Segments(op, next.String())
	if err != nil {
		return "", false, nil
	}
	return c.Server.Origin + pathOf(segments, strings.HasSuffix(next.EscapedPath(), "/")), true, nil
}

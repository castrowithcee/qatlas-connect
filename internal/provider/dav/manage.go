package dav

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// Calendar and address book management: MKCALENDAR or an extended MKCOL (RFC 5689) creates, PROPPATCH
// changes, and DELETE removes a collection. Each is one request on the discovered home set, never repeated
// and never redirected. Before it, one listing of the home set proves what is there.

const (
	methodMkcalendar = "MKCALENDAR"
	methodMkcol      = "MKCOL"
	methodProppatch  = "PROPPATCH"

	// homeBody reads what decides whether a child of a home set may be changed.
	homeBody = `<?xml version="1.0" encoding="UTF-8"?>` +
		`<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:prop>` +
		`<d:resourcetype/><d:displayname/><c:schedule-default-calendar-URL/></d:prop></d:propfind>`
)

// collectionKind names what a management call works on.
type collectionKind struct {
	calendars     bool
	noun, prefix  string
	namespace     string
	descriptionEl string
}

var (
	calendarCollection = collectionKind{true, "calendar", CalendarPrefix, caldavNS, "calendar-description"}
	bookCollection     = collectionKind{false, "address book", AddressbookPrefix, carddavN, "addressbook-description"}
)

// collectionChange holds checked values. A nil field is left alone and an empty description removes it.
type collectionChange struct {
	name, description, color *string
}

// lookup lists the home set once and returns the path of the child id, the child itself or nil, and
// whether the server marks it as the default calendar.
func (c *Client) lookup(ctx context.Context, op string, kind collectionKind, id string) (path []string,
	found *Resource, isDefault bool, err error) {
	home, err := c.Home(ctx, op, kind.calendars)
	if err != nil {
		return nil, nil, false, err
	}
	resources, err := c.propfind(ctx, op, home, "1", homeBody)
	if err != nil {
		return nil, nil, false, err
	}
	path = append(append([]string{}, home...), id)
	var defaults []string
	for i := range resources {
		segments, err := c.homeChild(op, resources[i].Href, home)
		if err != nil {
			return nil, nil, false, err
		}
		if equalSegments(segments, path) {
			found = &resources[i]
		}
		defaults = append(defaults, resources[i].Links[PropDefaultCalendar]...)
	}
	for _, href := range defaults {
		segments, err := c.Server.Segments(op, href)
		if err != nil {
			return nil, nil, false, err
		}
		isDefault = isDefault || equalSegments(segments, path)
	}
	return path, found, isDefault, nil
}

// existing is lookup for a change or a delete: the child must be there and be of the kind.
func (c *Client) existing(ctx context.Context, op string, kind collectionKind, id string) ([]string, *Resource, bool, error) {
	path, found, isDefault, err := c.lookup(ctx, op, kind, id)
	if err != nil {
		return nil, nil, false, err
	}
	if found == nil {
		return nil, nil, false, &provider.Error{Class: provider.ClassNotFound, Op: op,
			Message: "this account holds no such " + kind.noun + ", nothing was changed"}
	}
	if err := c.Failure(found, op); err != nil {
		return nil, nil, false, err
	}
	if kind.calendars && !found.Calendar || !kind.calendars && !found.Addressbook {
		return nil, nil, false, provider.Fail(op, "this collection is not of the kind "+kind.noun+", nothing was changed")
	}
	return path, found, isDefault, nil
}

func escapeXML(value string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(value))
	return b.String()
}

// properties returns the elements of the values to set, escaped.
func (k collectionKind) properties(change collectionChange) string {
	var b strings.Builder
	if change.name != nil {
		b.WriteString(`<d:displayname>` + escapeXML(*change.name) + `</d:displayname>`)
	}
	if change.description != nil && *change.description != "" {
		b.WriteString(`<c:` + k.descriptionEl + `>` + escapeXML(*change.description) + `</c:` + k.descriptionEl + `>`)
	}
	if change.color != nil {
		b.WriteString(`<a:calendar-color>` + escapeXML(*change.color) + `</a:calendar-color>`)
	}
	return b.String()
}

// document wraps inner in the root element of a management request.
func (k collectionKind) document(root, inner string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><` + root + ` xmlns:d="DAV:" xmlns:c="` + k.namespace +
		`" xmlns:a="` + appleNS + `">` + inner + `</` + root + `>`
}

func (k collectionKind) createRequest(change collectionChange) (method, body string) {
	props := k.properties(change)
	if k.calendars {
		return methodMkcalendar, k.document("c:mkcalendar", `<d:set><d:prop>`+props+`</d:prop></d:set>`)
	}
	return methodMkcol, k.document("d:mkcol", `<d:set><d:prop><d:resourcetype><d:collection/><c:addressbook/>`+
		`</d:resourcetype>`+props+`</d:prop></d:set>`)
}

func (k collectionKind) patchBody(change collectionChange) string {
	inner := ""
	if props := k.properties(change); props != "" {
		inner = `<d:set><d:prop>` + props + `</d:prop></d:set>`
	}
	if change.description != nil && *change.description == "" {
		inner += `<d:remove><d:prop><c:` + k.descriptionEl + `/></d:prop></d:remove>`
	}
	return k.document("d:propertyupdate", inner)
}

// collectionSend sends exactly one management request and never repeats it. It returns a success status and,
// for a 207, its body. A failure that leaves the outcome open carries writeUncertain.
func (c *Client) collectionSend(ctx context.Context, op string, kind collectionKind, method string,
	path []string, body string) (int, []byte, error) {
	if err := c.Limiter.Wait(ctx); err != nil {
		return 0, nil, provider.Waited(op, c.Server.subject(), err)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Server.Origin+pathOf(path, true), strings.NewReader(body))
	if err != nil {
		return 0, nil, provider.Fail(op, "the request could not be built")
	}
	req.ContentLength = int64(len(body))
	req.Header.Set("Authorization", c.Auth)
	req.Header.Set("Accept", "application/xml")
	if body != "" {
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	}
	response, err := c.HTTP.Do(req)
	if err != nil {
		failure := provider.Transport(op, c.Server.subject(), err)
		if failure.MayHaveArrived() {
			failure.Message += writeUncertain
		}
		return 0, nil, failure
	}
	defer response.Body.Close()
	status := response.StatusCode
	if status < 200 || status >= 300 {
		return 0, nil, c.collectionFailure(op, kind, method, response)
	}
	if status != http.StatusMultiStatus {
		return status, nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, MaxResponseBytes+1))
	if err != nil || len(data) > MaxResponseBytes {
		return 0, nil, provider.InvalidResponse(op, c.Server.subject()+" answered beyond the size limit"+writeUncertain)
	}
	return status, data, nil
}

// collectionFailure maps a refused or failed management request.
func (c *Client) collectionFailure(op string, kind collectionKind, method string, response *http.Response) error {
	creating := method == methodMkcalendar || method == methodMkcol
	var failure *provider.Error
	switch status := response.StatusCode; {
	case status == http.StatusMethodNotAllowed || status == http.StatusNotImplemented:
		failure = provider.Fail(op, c.Server.subject()+" does not offer this change of a "+kind.noun+", nothing was changed")
	case status == http.StatusForbidden:
		failure = &provider.Error{Class: provider.ClassPermission, Op: op,
			Message: c.Identity + " may not change this " + kind.noun + " on the server, nothing was changed"}
		if creating {
			failure.Message = c.Server.subject() + " does not let " + c.Identity + " create this " + kind.noun +
				" or one of its properties, nothing was created"
		}
	case creating && (status == http.StatusConflict || status == http.StatusFailedDependency):
		failure = provider.Fail(op, c.Server.subject()+" refused to create this "+kind.noun+", nothing was created")
	case status >= 500:
		mapped := c.statusBody(op, response)
		var providerErr *provider.Error
		if errors.As(mapped, &providerErr) {
			providerErr.Message += writeUncertain
		}
		return mapped
	default:
		return c.statusBody(op, response)
	}
	withOriginal(failure, response)
	return failure
}

// patchResult checks the per-property answer of a PROPPATCH. The parser keeps only the properties of a
// successful propstat, so a requested property that is missing was refused.
func (c *Client) patchResult(op string, data []byte, path []string, change collectionChange) error {
	unexpected := provider.InvalidResponse(op, c.Server.subject()+" did not answer for the changed collection"+writeUncertain)
	resources, err := c.Server.ParseMultiStatus(op, data)
	if err != nil || len(resources) != 1 {
		return unexpected
	}
	if found, err := c.Server.Segments(op, resources[0].Href); err != nil || !equalSegments(found, path) {
		return unexpected
	}
	var applied, refused []string
	for _, p := range []struct {
		asked      bool
		key, label string
	}{{change.name != nil, KeyName, "name"}, {change.description != nil, KeyDescription, "description"},
		{change.color != nil, KeyColor, "color"}} {
		if !p.asked {
			continue
		}
		if _, ok := resources[0].Text[p.key]; ok {
			applied = append(applied, p.label)
		} else {
			refused = append(refused, p.label)
		}
	}
	switch {
	case len(refused) == 0:
		return nil
	case len(applied) == 0:
		return provider.Fail(op, c.Server.subject()+" refused the change of "+strings.Join(refused, " and ")+
			", nothing was changed")
	}
	return provider.Fail(op, c.Server.subject()+" changed the "+strings.Join(applied, " and ")+
		" but refused the change of "+strings.Join(refused, " and "))
}

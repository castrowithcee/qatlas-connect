package dav

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Tools runs the calendar and contact tools of one provider. Its methods are capability handlers; the
// provider keeps the descriptors that publish them.
type Tools struct {
	// Bind reads the allow-list of a connection. It runs before any secret is read or request is sent.
	Bind func(resolved *config.Resolved) (Scope, error)
	// Open resolves the credential of the connection and returns a client bound to the scope.
	Open func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
		bound Scope) (*Client, error)
	// ProductID is the PRODID of the iCalendar objects it builds.
	ProductID string
	// LongIDs lets an event, task, or contact ID reach 255 bytes, where the default is 128.
	LongIDs bool
}

// validObject checks the ID of an event, task, or contact.
func (t Tools) validObject(id string) bool {
	if t.LongIDs {
		return validID(id, maxLongObjectID)
	}
	return ValidCollectionID(id)
}

// Bounds of the list tools.
const (
	defaultListLimit = 50
	maxListLimit     = 200
)

// listLimit applies the default and the bound of a list tool.
func listLimit(op string, limit int) (int, error) {
	if limit == 0 {
		return defaultListLimit, nil
	}
	if limit < 0 || limit > maxListLimit {
		return 0, provider.Fail(op, "limit must be between 1 and 200")
	}
	return limit, nil
}

// decode reads validated arguments strictly.
func decode[T any](op string, raw json.RawMessage) (T, error) {
	var input T
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return input, provider.Fail(op, "the validated arguments could not be read")
	}
	return input, nil
}

// allowed checks the calendar or address book argument against the allow-list before any secret or request.
func (t Tools) allowed(op string, resolved *config.Resolved, calendars bool, id string) (Scope, error) {
	bound, err := t.Bind(resolved)
	if err != nil {
		return Scope{}, err
	}
	if !ValidCollectionID(id) || !contains(bound.Of(calendars), id) {
		noun := "address book"
		if calendars {
			noun = "calendar"
		}
		return Scope{}, &provider.Error{Class: provider.ClassPermission, Op: op,
			Message: "this connection does not allow this " + noun}
	}
	return bound, nil
}

// CalendarsList lists the allow-listed calendars.
func (t Tools) CalendarsList(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, _ json.RawMessage) (any, error) {
	return t.list(ctx, resolved, secrets, red, true)
}

// AddressbooksList lists the allow-listed address books.
func (t Tools) AddressbooksList(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, _ json.RawMessage) (any, error) {
	return t.list(ctx, resolved, secrets, red, false)
}

func (t Tools) list(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, calendars bool) (any, error) {
	bound, err := t.Bind(resolved)
	if err != nil {
		return nil, err
	}
	if len(bound.Of(calendars)) == 0 {
		// Nothing of this kind is allowed, so nothing is asked of the server and no secret is read.
		return &CollectionsPage{Collections: []Collection{}}, nil
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	return client.List(ctx, calendars)
}

// ListTargets reads the calendars or address books the credential reaches. Both kinds sit at the top, the
// connection's current targets do not filter, and there is no paging, so there is never a cursor. The
// connection may still be a draft without targets.
func (t Tools) ListTargets(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, req config.TargetListRequest) (config.TargetPage, error) {
	var calendars bool
	var prefix string
	switch req.Kind {
	case "calendar":
		calendars, prefix = true, CalendarPrefix
	case "addressbook":
		prefix = AddressbookPrefix
	default:
		return config.TargetPage{}, &provider.InvalidRequestError{Message: "the kind is not one this provider offers"}
	}
	if req.Parent != "" || req.Cursor != "" {
		return config.TargetPage{}, &provider.InvalidRequestError{Message: "the kind has no parent and no further pages"}
	}
	if resolved == nil {
		return config.TargetPage{}, provider.Fail("open", "no connection was selected")
	}
	client, err := t.Open(ctx, resolved, secrets, red, Scope{})
	if err != nil {
		return config.TargetPage{}, err
	}
	page, err := client.Collect(ctx, calendars, ValidCollectionID)
	if err != nil {
		return config.TargetPage{}, err
	}
	entries := make([]config.TargetEntry, 0, len(page.Collections))
	for _, c := range page.Collections {
		name := c.Name
		if name == "" {
			name = c.ID
		}
		entries = append(entries, config.TargetEntry{Target: prefix + c.ID, Name: name, Kind: req.Kind})
	}
	return config.TargetPage{Entries: entries}, nil
}

// report sends one REPORT to a collection and reads the multi-status answer. A server answers an unsupported
// collation with 403; that is reported as a request error, not a denial.
func (c *Client) report(ctx context.Context, op string, calendars bool, collection, body string,
	collation bool) (base []string, resources []Resource, err error) {
	home, err := c.Home(ctx, op, calendars)
	if err != nil {
		return nil, nil, err
	}
	base = append(append([]string{}, home...), collection)
	data, _, err := c.request(ctx, op, methodReport, base, true, "1", body, http.StatusMultiStatus, MaxResponseBytes)
	if err != nil {
		var failure *provider.Error
		if collation && errors.As(err, &failure) && failure.Class == provider.ClassPermission {
			return nil, nil, &provider.Error{Class: provider.ClassProviderError, Op: op, Original: failure.Original,
				Message: c.Server.subject() + " rejected the filter, possibly because it does not support a collation"}
		}
		return nil, nil, err
	}
	resources, err = c.Server.ParseMultiStatus(op, data)
	return base, resources, err
}

// object reads one stored event or contact below its collection.
func (c *Client) object(ctx context.Context, op string, calendars bool, collection, id string) ([]byte, http.Header, []string, error) {
	home, err := c.Home(ctx, op, calendars)
	if err != nil {
		return nil, nil, nil, err
	}
	path := append(append([]string{}, home...), collection, id)
	data, header, err := c.request(ctx, op, methodGet, path, false, "", "", http.StatusOK, MaxEventBytes)
	return data, header, path, err
}

// childID binds an href of the answer to the collection: it must be a direct child. The message names a
// calendar for address books too, which providers already report. A child whose id cannot be addressed ends
// the call, except on a generic server, where it yields an empty id and the caller leaves the entry out.
func (c *Client) childID(op, href string, base []string) (string, error) {
	segments, err := c.Server.segments(op, href, c.Server.Generic)
	if err != nil {
		return "", err
	}
	outside := provider.InvalidResponse(op, c.Server.subject()+" answered with a node outside the requested calendar")
	if len(segments) != len(base)+1 || !equalSegments(segments[:len(base)], base) {
		return "", outside
	}
	id := segments[len(base)]
	switch {
	case c.Server.Generic && !validID(id, maxLongObjectID):
		return "", nil
	case c.Server.Generic || ValidCollectionID(id):
		return id, nil
	}
	return "", outside
}

// truncate cuts a sorted list at limit and reports whether it did.
func truncate[T any](items []T, limit int) ([]T, bool) {
	if len(items) > limit {
		return items[:limit], true
	}
	return items, false
}

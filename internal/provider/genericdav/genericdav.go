// Package genericdav implements controlled access to the CalDAV and CardDAV service of any provider that
// offers the two standards. The person names the server by an https address, with or without a path, and a
// user name and a password or app password; Basic authentication is the only scheme.
//
// Discovery finds the calendars and address books itself: the current-user-principal and the home set at the
// address, else the same below /.well-known/caldav and /.well-known/carddav. A redirect is followed only
// during discovery, at most five times, and only to https on the same host and port. Every location an answer
// names must lie on that host and port too, else the call ends and says the provider points to another
// server, so the credential never leaves the server the address names. Outside discovery no redirect is
// followed.
//
// A calendar or address book is created, changed, or deleted only under an ID a target names.
//
// A connection must list the collections it may reach as calendar/ID and addressbook/ID targets, where ID is
// the last path segment of the collection below its home set. Only listed collections are reported. Display
// names, descriptions, and the contents of events, tasks, and contacts arrive from the server and are
// untrusted data.
//
// A write of an object is one conditional request that is never repeated or redirected. Before it, a
// replacement or a delete reads the object to prove its kind and its etag, since a calendar mixes events and
// tasks; a weak etag is compared without its W/ prefix.
package genericdav

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/ratelimit"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Provider is the provider name used in the configuration and as the operation namespace.
const Provider = "dav"

// The secret roles of one account: the user name, which may be an e-mail address, and the password or an
// app password.
const (
	roleUsername = "username"
	rolePassword = "password"
)

const (
	collectionsSensitivity = "dav-collections"
	eventsSensitivity      = "dav-events"
	tasksSensitivity       = "dav-tasks"
	contactsSensitivity    = "dav-contacts"
	defaultTimeout         = 30 * time.Second
	maxUsernameLen         = 256
	maxPasswordLen         = 1024
	productID              = "-//Qatlas//DAV//EN"
)

// limiters holds the budget of every account this process has used. A server documents no request budget, so
// there is no proactive spacing.
var limiters = ratelimit.NewRegistry(0)

// transport carries every request. A nil value is the provider core's transport; the package's tests replace it.
var transport http.RoundTripper

// Client binds one account to the server of its address and the allow-list of its connection.
type Client = dav.Client

// tools runs the calendar, task, and contact tools on the shared DAV client.
var tools = dav.Tools{Bind: boundScope, Open: openWith, ProductID: productID, LongIDs: true}

// Open resolves the account of one selected connection and returns a client for its scope.
func Open(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor) (*Client, error) {
	bound, err := boundScope(resolved)
	if err != nil {
		return nil, err
	}
	return openWith(ctx, resolved, secrets, red, bound)
}

// openWith checks the address before it reads a secret, so a connection that cannot be valid reads none.
func openWith(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
	bound dav.Scope) (*Client, error) {
	const op = "open"
	origin, base, err := parseAddress(resolved.BaseURL)
	if err != nil {
		return nil, provider.Fail(op, err.Error())
	}
	if secrets == nil {
		return nil, provider.Fail(op, "no credential resolver was configured")
	}
	username, _, err := role(ctx, resolved, secrets, roleUsername)
	if err != nil {
		return nil, err
	}
	if !validUsername(username) {
		return nil, &provider.Error{Class: provider.ClassAuth, Op: op, Message: "the user name is unusable"}
	}
	password, trust, err := role(ctx, resolved, secrets, rolePassword)
	if err != nil {
		return nil, err
	}
	if !validPassword(password) {
		return nil, &provider.Error{Class: provider.ClassAuth, Op: op, Message: "the password is unusable"}
	}
	pair := username + ":" + password
	encoded := base64.StdEncoding.EncodeToString([]byte(pair))
	header := "Basic " + encoded
	if red != nil {
		red.Add(password, pair, encoded, header)
	}
	client := &Client{
		Server: dav.Server{Name: "server", Origin: origin, Generic: true}, Auth: header, Base: base,
		HTTP: newClient(trust), Limiter: limiters.For(origin + "\x00" + username + "\x00" + password),
		Status: mapStatus, Identity: "this account", Scope: bound,
	}
	client.Discover = client.FindHome
	return client, nil
}

func role(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, name string) (string, provider.Trust, error) {
	value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, name)
	return value.Secret, provider.TrustOf(value), err
}

func boundScope(resolved *config.Resolved) (dav.Scope, error) {
	if resolved == nil {
		return dav.Scope{}, provider.Fail("open", "no connection was selected")
	}
	bound, err := scopeOf(resolved)
	if err != nil {
		return dav.Scope{}, provider.Fail("open", err.Error())
	}
	return bound, nil
}

// newClient bounds every request in time and hands every redirect back unfollowed: discovery decides about
// one itself, since Go would turn a followed PROPFIND into a GET.
func newClient(trust provider.Trust) *http.Client {
	return provider.RedirectClient(defaultTimeout, transport, trust, func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	})
}

// mapStatus maps an HTTP status to a stable class. It never reads a body; the message has no server text.
func mapStatus(op string, status int) error {
	return provider.ClassifyStatus(op, status, provider.StatusTexts{
		Subject:    "the server",
		Auth:       "the server rejected the user name or the password",
		Permission: "this account may not read this collection",
		NotFound:   "this account does not hold this location",
	})
}

// TestConnection runs the discovery of every kind the targets bind: it passes only when a home set exists for
// each of them.
func TestConnection(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor) (provider.Class, error) {
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return classOf(err)
	}
	for _, calendars := range []bool{true, false} {
		if len(client.Scope.Of(calendars)) == 0 {
			continue
		}
		if _, err := client.Home(ctx, "test connection", calendars); err != nil {
			return classOf(err)
		}
	}
	return provider.ClassOK, nil
}

// classOf is the class of a failed test; an error that is no provider error is the caller's to see.
func classOf(err error) (provider.Class, error) {
	var providerErr *provider.Error
	if errors.As(err, &providerErr) {
		return providerErr.Class, nil
	}
	return "", err
}

// validUsername accepts any text without a colon, which Basic authentication cannot carry, or a control
// character; an e-mail address is one.
func validUsername(value string) bool {
	if value == "" || len(value) > maxUsernameLen || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if r == ':' || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// validPassword accepts any text without a control character; it need not be ASCII.
func validPassword(value string) bool {
	if value == "" || len(value) > maxPasswordLen || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Register adds the metadata, the connection test, the target browser, and the tools.
func Register(reg *capability.Registry) error {
	if err := reg.RegisterProvider(metadata, TestConnection); err != nil {
		return err
	}
	if err := reg.RegisterTargetBrowser(Provider, capability.TargetBrowser{List: listTargets, ResolveURL: resolveTargetURL}); err != nil {
		return err
	}
	return reg.Register(Provider,
		capability.Operation{Descriptor: calendarsList, Handler: capability.Handler(tools.CalendarsList)},
		capability.Operation{Descriptor: addressbooksList, Handler: capability.Handler(tools.AddressbooksList)},
		capability.Operation{Descriptor: calendarsCreate, Handler: capability.Handler(tools.CalendarsCreate)},
		capability.Operation{Descriptor: calendarsUpdate, Handler: capability.Handler(tools.CalendarsUpdate)},
		capability.Operation{Descriptor: calendarsDelete, Handler: capability.Handler(tools.CalendarsDelete),
			ConfirmationSummary: deleteSummary(calendarWrite)},
		capability.Operation{Descriptor: addressbooksCreate, Handler: capability.Handler(tools.AddressbooksCreate)},
		capability.Operation{Descriptor: addressbooksUpdate, Handler: capability.Handler(tools.AddressbooksUpdate)},
		capability.Operation{Descriptor: addressbooksDelete, Handler: capability.Handler(tools.AddressbooksDelete),
			ConfirmationSummary: deleteSummary(bookWrite)},
		capability.Operation{Descriptor: eventsList, Handler: capability.Handler(tools.EventsList)},
		capability.Operation{Descriptor: eventsGet, Handler: capability.Handler(tools.EventsGet)},
		capability.Operation{Descriptor: tasksList, Handler: capability.Handler(tools.TasksList)},
		capability.Operation{Descriptor: tasksGet, Handler: capability.Handler(tools.TasksGet)},
		capability.Operation{Descriptor: contactsList, Handler: capability.Handler(tools.ContactsList)},
		capability.Operation{Descriptor: contactsGet, Handler: capability.Handler(tools.ContactsGet)},
		capability.Operation{Descriptor: eventsCreate, Handler: capability.Handler(tools.EventsCreate)},
		capability.Operation{Descriptor: eventsUpdate, Handler: capability.Handler(tools.EventsUpdate)},
		capability.Operation{Descriptor: eventsDelete, Handler: capability.Handler(tools.EventsDelete)},
		capability.Operation{Descriptor: tasksCreate, Handler: capability.Handler(tools.TasksCreate)},
		capability.Operation{Descriptor: tasksUpdate, Handler: capability.Handler(tools.TasksUpdate)},
		capability.Operation{Descriptor: tasksDelete, Handler: capability.Handler(tools.TasksDelete)},
		capability.Operation{Descriptor: contactsCreate, Handler: capability.Handler(tools.ContactsCreate)},
		capability.Operation{Descriptor: contactsUpdate, Handler: capability.Handler(tools.ContactsUpdate)},
		capability.Operation{Descriptor: contactsDelete, Handler: capability.Handler(tools.ContactsDelete)},
	)
}

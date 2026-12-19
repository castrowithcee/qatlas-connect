// Package infomaniakdav implements controlled access to the CalDAV and CardDAV service of
// Infomaniak Sync (https://www.infomaniak.com/en/support/faq/2432/sync-your-contacts-and-calendars-across-
// all-your-devices). It lists the calendars and address books of one Infomaniak identity and reads, creates,
// replaces, and deletes events of the allow-listed calendars, and reads the contacts of the allow-listed address
// books.
//
// The origin is fixed to https://sync.infomaniak.com and cannot be configured, and no redirect is ever
// followed, so the basic-auth credential never leaves that origin. Discovery follows the DAV chain: the
// current-user-principal of the root, then the calendar-home-set or addressbook-home-set of that principal,
// then one depth 1 PROPFIND of that home set. Every location the server names is untrusted: it must be on
// the fixed origin and, for a collection, a direct child of the discovered home set.
//
// A connection must list the collections it may reach as calendar/ID and addressbook/ID targets, where ID is
// the last path segment of the collection below its home set. Only listed collections are reported; a kind
// without any target lists an empty set without contacting Infomaniak. Display names, descriptions, and
// colors arrive from the provider and are untrusted data.
package infomaniakdav

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/ratelimit"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Provider is the provider name used in the configuration and as the operation namespace.
const Provider = "infomaniak.dav"

// The secret roles of one identity: the personal user name shown in the Infomaniak sync settings (for
// example AB12345) and an application password created for it.
const (
	roleUserID      = "user-id"
	roleAppPassword = "app-password"
)

const (
	// origin is the fixed Infomaniak Sync endpoint. It is deliberately not derived from the configuration.
	origin = "https://sync.infomaniak.com"
	// dataSensitivity classifies results as calendar and address book metadata of the identity;
	// eventsSensitivity classifies event contents.
	dataSensitivity   = "infomaniak-dav-collections"
	eventsSensitivity = "infomaniak-dav-events"
	// contactsSensitivity classifies contact contents, which are personal data.
	contactsSensitivity = "infomaniak-dav-contacts"
	defaultTimeout      = 30 * time.Second
	maxUserIDLen        = 64
	maxSecretLen        = 1024
)

// limiters holds the budget of every identity this process has used. Infomaniak documents no request budget
// for sync, so there is no proactive spacing.
var limiters = ratelimit.NewRegistry(0)

// transport carries every request. A nil value is Go's default transport; the package's tests replace it.
var transport http.RoundTripper

// Client binds one identity to the fixed Infomaniak Sync origin and the allow-list of its connection.
type Client = dav.Client

// tools runs the calendar and contact tools on the shared DAV client.
var tools = dav.Tools{Bind: boundScope, Open: openWith, ProductID: productID}

// Open resolves the identity of one selected connection and returns a client for its scope.
func Open(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor) (*Client, error) {
	const op = "open"
	bound, err := boundScope(resolved)
	if err != nil {
		return nil, err
	}
	return openWith(ctx, resolved, secrets, red, bound)
}

func openWith(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor, bound dav.Scope) (*Client, error) {
	const op = "open"
	if secrets == nil {
		return nil, providerError(op, "no credential resolver was configured")
	}
	userID, _, err := role(ctx, resolved, secrets, roleUserID)
	if err != nil {
		return nil, err
	}
	if !validUserID(userID) {
		return nil, &provider.Error{Class: provider.ClassAuth, Op: op, Message: "the Infomaniak user name is unusable"}
	}
	password, trust, err := role(ctx, resolved, secrets, roleAppPassword)
	if err != nil {
		return nil, err
	}
	if !validPassword(password) {
		return nil, &provider.Error{Class: provider.ClassAuth, Op: op, Message: "the Infomaniak application password is unusable"}
	}
	pair := userID + ":" + password
	encoded := base64.StdEncoding.EncodeToString([]byte(pair))
	header := "Basic " + encoded
	if red != nil {
		red.Add(password, pair, encoded, header)
	}
	return &Client{
		Server: server, Auth: header, HTTP: newSyncClient(trust), Limiter: limiters.For(userID + "\x00" + password),
		Status: statusError, Identity: "this Infomaniak identity", Scope: bound,
	}, nil
}

func role(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, name string) (string, provider.Trust, error) {
	value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, name)
	return value.Secret, provider.TrustOf(value), err
}

func boundScope(resolved *config.Resolved) (dav.Scope, error) {
	if resolved == nil {
		return dav.Scope{}, providerError("open", "no connection was selected")
	}
	bound, err := scopeOf(resolved)
	if err != nil {
		return dav.Scope{}, providerError("open", err.Error())
	}
	return bound, nil
}

// newSyncClient bounds every request in time and refuses every redirect.
func newSyncClient(trust provider.Trust) *http.Client {
	return provider.RedirectClient(defaultTimeout, transport, trust, func(*http.Request, []*http.Request) error {
		return &provider.RedirectRefused{Message: "refused to follow a redirect from the Infomaniak sync service"}
	})
}

// TestConnection performs the smallest authenticated read: the principal discovery request.
func TestConnection(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor) (provider.Class, error) {
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		var providerErr *provider.Error
		if errors.As(err, &providerErr) {
			return providerErr.Class, nil
		}
		return "", err
	}
	if _, err := client.DiscoverPrincipal(ctx, "test connection"); err != nil {
		var providerErr *provider.Error
		if errors.As(err, &providerErr) {
			return providerErr.Class, nil
		}
		return provider.ClassProviderError, nil
	}
	return provider.ClassOK, nil
}

func validBaseURL(raw string) error {
	if !strings.EqualFold(strings.TrimRight(strings.TrimSpace(raw), "/"), origin) {
		return errors.New("an Infomaniak DAV service connects to a fixed Infomaniak host; leave base_url out or " +
			"set it to " + origin)
	}
	return nil
}

// Register adds Infomaniak DAV metadata, its connection test, and its read operations.
func Register(reg *capability.Registry) error {
	if err := reg.RegisterProvider(config.ProviderMetadata{
		ID: Provider, Name: "Infomaniak Calendar and Contacts", FormerIDs: []string{"infomaniakdav"}, RenamedTools: renamedTools, DefaultBaseURL: origin, ValidateBaseURL: validBaseURL,
		DefaultEffects: []config.Effect{config.EffectRead},
		Description:    "Infomaniak Sync over CalDAV and CardDAV, calendars and address books of one identity listed, calendar events read, created, changed, and deleted, contacts read",
		SecretRoles: []config.SecretRole{{
			Name: roleUserID, Identifier: true,
			Description: "Personal user name of the Infomaniak sync identity, shown in the Infomaniak " +
				"synchronisation settings (for example AB12345)",
		}, {
			Name: roleAppPassword,
			Description: "Application password created in the Infomaniak Manager for this identity; it can be " +
				"revoked on its own and replaces the account password for DAV clients",
		}},
		Target: config.TargetMetadata{
			Label:    "calendars and address books",
			Required: true,
			Multiple: true,
			Description: "an allow-list of calendar/ID and addressbook/ID targets, where ID is the last path " +
				"segment of the collection below the home set; at least one is required, and only listed " +
				"collections are reported",
			Kinds: []config.TargetKind{{
				Name:        "calendar",
				Description: "one calendar by its last path segment; repeatable; no wildcards",
				Forms:       []string{"calendar/ID"},
			}, {
				Name:        "addressbook",
				Description: "one address book by its last path segment; repeatable; no wildcards",
				Forms:       []string{"addressbook/ID"},
			}},
			Validate:    validateTarget,
			ValidateSet: func(values []string) error { _, err := parseScope(values); return err },
			Reaches:     reaches,
		},
		Profiles: []config.ToolProfile{{
			ID: "read", Title: "Read calendars, address books, events, and contacts", Recommended: true,
			Description: "lists the allow-listed calendars and address books and reads events of allow-listed calendars and contacts of allow-listed address books; changes nothing",
			Tools: []string{calendarsList.ID, addressbooksList.ID, eventsList.ID, eventsGet.ID, contactsList.ID,
				contactsGet.ID},
		}, {
			ID: "events", Title: "Read and write calendar events",
			Description: "also creates an event and replaces one event given its etag in an allow-listed calendar, " +
				"with confirmation; an attendee may receive an invitation; never deletes, which only a tools list " +
				"naming events.delete allows",
			Tools: []string{calendarsList.ID, addressbooksList.ID, eventsList.ID, eventsGet.ID, contactsList.ID,
				contactsGet.ID, eventsCreate.ID, eventsUpdate.ID},
		}, {
			ID: "contacts", Title: "Read and write contacts",
			Description: "also creates a contact and replaces one contact given its etag in an allow-listed address " +
				"book, with confirmation; never deletes, which only a tools list naming contacts.delete allows",
			Tools: []string{calendarsList.ID, addressbooksList.ID, eventsList.ID, eventsGet.ID, contactsList.ID,
				contactsGet.ID, contactsCreate.ID, contactsUpdate.ID},
		}},
	}, TestConnection); err != nil {
		return err
	}
	if err := reg.RegisterTargetBrowser(Provider, capability.TargetBrowser{List: tools.ListTargets, ResolveURL: ResolveTargetURL}); err != nil {
		return err
	}
	return reg.Register(Provider,
		capability.Operation{Descriptor: calendarsList, Handler: invokeCalendarsList},
		capability.Operation{Descriptor: addressbooksList, Handler: invokeAddressbooksList},
		capability.Operation{Descriptor: eventsList, Handler: invokeEventsList},
		capability.Operation{Descriptor: eventsGet, Handler: invokeEventsGet},
		capability.Operation{Descriptor: contactsList, Handler: invokeContactsList},
		capability.Operation{Descriptor: contactsGet, Handler: invokeContactsGet},
		capability.Operation{Descriptor: eventsCreate, Handler: invokeEventsCreate},
		capability.Operation{Descriptor: eventsUpdate, Handler: invokeEventsUpdate},
		capability.Operation{Descriptor: eventsDelete, Handler: invokeEventsDelete},
		capability.Operation{Descriptor: contactsCreate, Handler: invokeContactsCreate},
		capability.Operation{Descriptor: contactsUpdate, Handler: invokeContactsUpdate},
		capability.Operation{Descriptor: contactsDelete, Handler: invokeContactsDelete},
	)
}

// statusError maps an HTTP status to a stable class. It never reads a body; the message has no provider text.
func statusError(op string, status int) error {
	switch status {
	case http.StatusUnauthorized:
		return &provider.Error{Class: provider.ClassAuth, Op: op,
			Message: "Infomaniak rejected the user name or the application password"}
	case http.StatusForbidden:
		return &provider.Error{Class: provider.ClassPermission, Op: op,
			Message: "this Infomaniak identity may not read this collection"}
	case http.StatusNotFound:
		return &provider.Error{Class: provider.ClassNotFound, Op: op,
			Message: "this Infomaniak identity does not hold this location"}
	case http.StatusTooManyRequests:
		return &provider.Error{Class: provider.ClassRateLimited, Op: op, Message: "Infomaniak rate-limited the operation"}
	case http.StatusServiceUnavailable:
		return &provider.Error{Class: provider.ClassUnreachable, Op: op, Message: "Infomaniak sync is unavailable"}
	case http.StatusGatewayTimeout:
		return &provider.Error{Class: provider.ClassTimeout, Op: op, Message: "Infomaniak did not answer in time"}
	default:
		return &provider.Error{Class: provider.ClassProviderError, Op: op,
			Message: fmt.Sprintf("Infomaniak rejected the operation (HTTP %d)", status)}
	}
}

func providerError(op, message string) error {
	return &provider.Error{Class: provider.ClassProviderError, Op: op, Message: message}
}

func validUserID(value string) bool {
	if value == "" || len(value) > maxUserIDLen {
		return false
	}
	for _, r := range value {
		if r == ':' || r < 0x21 || r == 0x7f {
			return false
		}
	}
	return true
}

func validPassword(value string) bool {
	if len(value) < 8 || len(value) > maxSecretLen {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < 0x21 || value[i] > 0x7e {
			return false
		}
	}
	return true
}

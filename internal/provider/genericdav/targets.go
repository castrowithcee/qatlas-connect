package genericdav

import (
	"context"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// wording is what the target checks say to the user.
var wording = dav.Wording{
	Duplicate: "the DAV target list names a collection more than once",
	Empty:     "a DAV connection needs at least one calendar/ID or addressbook/ID target",
	TooMany:   "a DAV connection may list at most 100 targets per kind",
	Form:      "a DAV target must be calendar/ID or addressbook/ID",
	ID: "a DAV target ID must be one literal path segment of at most 128 " +
		"bytes without separators, percent signs, or control characters",
}

func scopeOf(resolved *config.Resolved) (dav.Scope, error) {
	return wording.ParseScope(provider.TargetsOf(resolved))
}

func validateTarget(raw string) error {
	_, _, err := wording.ParseTarget(strings.TrimSpace(raw))
	return err
}

// toolKinds names, for every tool, the kind of target it needs. calendars.list and address-books.list each
// need their own kind: they list only what the bound allow-list names.
var toolKinds = map[string]string{
	calendarsList.ID: "calendar", eventsList.ID: "calendar", eventsGet.ID: "calendar",
	tasksList.ID: "calendar", tasksGet.ID: "calendar",
	addressbooksList.ID: "addressbook", contactsList.ID: "addressbook", contactsGet.ID: "addressbook",
	eventsCreate.ID: "calendar", eventsUpdate.ID: "calendar", eventsDelete.ID: "calendar",
	tasksCreate.ID: "calendar", tasksUpdate.ID: "calendar", tasksDelete.ID: "calendar",
	calendarsCreate.ID: "calendar", calendarsUpdate.ID: "calendar", calendarsDelete.ID: "calendar",
	addressbooksCreate.ID: "addressbook", addressbooksUpdate.ID: "addressbook", addressbooksDelete.ID: "addressbook",
	contactsCreate.ID: "addressbook", contactsUpdate.ID: "addressbook", contactsDelete.ID: "addressbook",
}

var reaches = wording.Reaches(toolKinds)

// listTargets reads the calendars or address books the credential reaches.
func listTargets(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
	req config.TargetListRequest) (config.TargetPage, error) {
	return tools.ListTargets(ctx, resolved, secrets, red, req)
}

// resolveTargetURL resolves nothing: a collection URL says nothing the listing does not.
func resolveTargetURL(_ context.Context, _ *config.Resolved, _ *secret.Resolver, _ *redact.Redactor,
	_, _ string) ([]config.TargetEntry, error) {
	return nil, nil
}

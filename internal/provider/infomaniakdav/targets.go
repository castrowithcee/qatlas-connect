package infomaniakdav

import (
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

// wording is what the target checks say to the user.
var wording = dav.Wording{
	Duplicate: "the Infomaniak DAV target list names a collection more than once",
	Empty:     "an Infomaniak DAV connection needs at least one calendar/ID or addressbook/ID target",
	TooMany:   "an Infomaniak DAV connection may list at most 100 targets per kind",
	Form:      "an Infomaniak DAV target must be calendar/ID or addressbook/ID",
	ID: "an Infomaniak DAV target ID must be one literal path segment of at most 128 " +
		"bytes without separators, percent signs, or control characters",
}

func scopeOf(resolved *config.Resolved) (dav.Scope, error) {
	return parseScope(provider.TargetsOf(resolved))
}

func parseScope(values []string) (dav.Scope, error) { return wording.ParseScope(values) }

func validateTarget(raw string) error {
	_, _, err := wording.ParseTarget(strings.TrimSpace(raw))
	return err
}

// toolKinds names, for every tool, the kind of target it needs. calendars.list and address-books.list each
// need their own kind: they list only what the bound allow-list names.
var toolKinds = map[string]string{
	calendarsList.ID: "calendar", eventsList.ID: "calendar", eventsGet.ID: "calendar",
	eventsCreate.ID: "calendar", eventsUpdate.ID: "calendar", eventsDelete.ID: "calendar",
	addressbooksList.ID: "addressbook", contactsList.ID: "addressbook", contactsGet.ID: "addressbook",
	contactsCreate.ID: "addressbook", contactsUpdate.ID: "addressbook", contactsDelete.ID: "addressbook",
}

var reaches = wording.Reaches(toolKinds)

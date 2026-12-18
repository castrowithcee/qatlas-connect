package genericdav

import "github.com/castrowithcee/qatlas-connect/internal/config"

var metadata = config.ProviderMetadata{
	ID: Provider, Name: "Calendar and contacts (other provider)", NameDE: "Kalender und Kontakte (anderer Anbieter)",
	ValidateBaseURL: validBaseURL,
	DefaultEffects:  []config.Effect{config.EffectRead},
	Description: "Any server with CalDAV and CardDAV, found from its address, calendars and address books listed, " +
		"calendar events, tasks, and contacts read",
	SecretRoles: []config.SecretRole{{
		Name:        roleUsername,
		Description: "User name of the account on the server, often an e-mail address",
	}, {
		Name: rolePassword,
		Description: "Password of the account or, where the server offers it, an app password, which can be " +
			"revoked on its own",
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
		ValidateSet: func(values []string) error { _, err := wording.ParseScope(values); return err },
		Reaches:     reaches,
	},
	Profiles: []config.ToolProfile{{
		ID: "read", Title: "Read calendars, address books, events, tasks, and contacts", Recommended: true,
		Description: "lists the allow-listed calendars and address books and reads events and tasks of " +
			"allow-listed calendars and contacts of allow-listed address books; changes nothing",
		Tools: []string{calendarsList.ID, addressbooksList.ID, eventsList.ID, eventsGet.ID, tasksList.ID,
			tasksGet.ID, contactsList.ID, contactsGet.ID},
	}},
}

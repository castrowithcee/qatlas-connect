package genericdav

import "github.com/castrowithcee/qatlas-connect/internal/config"

var metadata = config.ProviderMetadata{
	ID: Provider, Name: "Calendar and contacts (other provider)", NameDE: "Kalender und Kontakte (anderer Anbieter)",
	ValidateBaseURL: validBaseURL,
	DefaultEffects:  []config.Effect{config.EffectRead},
	Description: "Any server with CalDAV and CardDAV, found from its address, calendars and address books listed, " +
		"calendars, address books, events, tasks, and contacts created, changed, and deleted",
	SecretRoles: []config.SecretRole{{
		Name:        roleUsername,
		Identifier:  true,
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
		Tools: readTools(),
	}, {
		ID: "events", Title: "Read and write calendar events",
		Description: "also creates an event and replaces one event given its etag in an allow-listed calendar, " +
			"and creates and changes such a calendar, with confirmation; an attendee may receive an invitation; " +
			"never deletes, which only a tools list naming events.delete or calendars.delete allows",
		Tools: append(readTools(), eventsCreate.ID, eventsUpdate.ID, calendarsCreate.ID, calendarsUpdate.ID),
	}, {
		ID: "tasks", Title: "Read and write calendar tasks",
		Description: "also creates a task and replaces one task given its etag in an allow-listed calendar, " +
			"and creates and changes such a calendar, with confirmation; never deletes, which only a tools list " +
			"naming tasks.delete or calendars.delete allows",
		Tools: append(readTools(), tasksCreate.ID, tasksUpdate.ID, calendarsCreate.ID, calendarsUpdate.ID),
	}, {
		ID: "contacts", Title: "Read and write contacts",
		Description: "also creates a contact and replaces one contact given its etag in an allow-listed address " +
			"book, and creates and changes such an address book, with confirmation; never deletes, which only a " +
			"tools list naming contacts.delete or address-books.delete allows",
		Tools: append(readTools(), contactsCreate.ID, contactsUpdate.ID, addressbooksCreate.ID, addressbooksUpdate.ID),
	}},
}

// readTools lists the tools of the read profile, which the writing profiles extend.
func readTools() []string {
	return []string{calendarsList.ID, addressbooksList.ID, eventsList.ID, eventsGet.ID, tasksList.ID,
		tasksGet.ID, contactsList.ID, contactsGet.ID}
}

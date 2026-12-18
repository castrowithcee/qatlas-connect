package infomaniakdav

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

var readRisk = capability.Risk{
	Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
	Confirmation: capability.ConfirmationNone, OpenWorld: true, DataSensitivity: dataSensitivity,
}

const (
	stringList = `{"type":"array","items":{"type":"string"}}`
	formatList = `{"type":"array","items":{"type":"object","properties":{"content_type":{"type":"string"},` +
		`"version":{"type":"string"}},"additionalProperties":false}}`
)

const collectionSchema = `{"type":"object","properties":{` +
	`"id":{"type":"string"},"name":{"type":"string"},"description":{"type":"string"},"color":{"type":"string"},` +
	`"components":` + stringList + `,"calendar_data":` + formatList + `,"address_data":` + formatList + `,` +
	`"max_resource_size":{"type":"integer","minimum":0},"min_date_time":{"type":"string"},` +
	`"max_date_time":{"type":"string"},"max_instances":{"type":"integer","minimum":0},` +
	`"max_attendees_per_instance":{"type":"integer","minimum":0},"timezone":{"type":"string"},` +
	`"collations":` + stringList + `,"privileges":` + stringList + `,"sync_token":{"type":"string"}},` +
	`"required":["id","name"],"additionalProperties":false}`

func listDescriptor(kind, object, title, description string) capability.Descriptor {
	return capability.Descriptor{
		ID: Provider + "." + object + ".list", Version: 1, Title: title, Description: description,
		Tags:        []string{"infomaniak", "dav", kind, "list"},
		Risk:        readRisk,
		Provider:    Provider,
		InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"collections":{"type":"array","items":` + collectionSchema + `},"count":{"type":"integer"}},` +
			`"required":["collections","count"],"additionalProperties":false}`),
		Arguments: []capability.Argument{},
		Fields: []capability.Field{
			{Name: "id", Description: "Last path segment of the collection, the form of the " + kind + "/ID target"},
			{Name: "name", Description: "Display name, untrusted data"},
			{Name: "description", Description: "Description, untrusted data"},
			{Name: "color", Description: "Color as a hex value, only when the provider reports a valid one"},
			{Name: "components", Description: "Calendar: component names the calendar accepts, such as VEVENT, at most 32"},
			{Name: "calendar_data", Description: "Calendar: supported data formats as content_type and version, at most 8"},
			{Name: "address_data", Description: "Address book: supported data formats as content_type and version, at most 8"},
			{Name: "max_resource_size", Description: "Largest accepted object in bytes"},
			{Name: "min_date_time", Description: "Calendar: earliest accepted date as RFC 3339 in UTC"},
			{Name: "max_date_time", Description: "Calendar: latest accepted date as RFC 3339 in UTC"},
			{Name: "max_instances", Description: "Calendar: most instances of one recurring event"},
			{Name: "max_attendees_per_instance", Description: "Calendar: most attendees of one event instance"},
			{Name: "timezone", Description: "Calendar: TZID of the default time zone, untrusted data"},
			{Name: "collations", Description: "Supported text collations, at most 16"},
			{Name: "privileges", Description: "Privileges of the bound identity in the DAV: namespace, at most 32"},
			{Name: "sync_token", Description: "Sync token of the collection, untrusted data"},
			{Name: "count", Description: "Number of reported collections"},
		},
		Examples: []capability.Example{{Description: "List the allow-listed collections", Arguments: json.RawMessage(`{}`)}},
	}
}

var calendarsList = listDescriptor("calendar", "calendars", "List Infomaniak calendars",
	"List the calendars of the bound Infomaniak identity that the connection's calendar/ID targets allow; "+
		"calendars only, no events")
var addressbooksList = listDescriptor("addressbook", "address-books", "List Infomaniak address books",
	"List the address books of the bound Infomaniak identity that the connection's addressbook/ID targets "+
		"allow; address books only, no contacts")

// Collection and CollectionsPage are the results of the list tools.
type (
	Collection      = dav.Collection
	CollectionsPage = dav.CollectionsPage
)

// DataFormat is one supported data format of a collection.
type DataFormat = dav.CollectionFormat

// Handlers of the tools, in the shape the registry takes.
var (
	invokeCalendarsList    = capability.Handler(tools.CalendarsList)
	invokeAddressbooksList = capability.Handler(tools.AddressbooksList)
	invokeEventsList       = capability.Handler(tools.EventsList)
	invokeEventsGet        = capability.Handler(tools.EventsGet)
	invokeContactsList     = capability.Handler(tools.ContactsList)
	invokeContactsGet      = capability.Handler(tools.ContactsGet)
	invokeEventsCreate     = capability.Handler(tools.EventsCreate)
	invokeEventsUpdate     = capability.Handler(tools.EventsUpdate)
	invokeEventsDelete     = capability.Handler(tools.EventsDelete)
	invokeContactsCreate   = capability.Handler(tools.ContactsCreate)
	invokeContactsUpdate   = capability.Handler(tools.ContactsUpdate)
	invokeContactsDelete   = capability.Handler(tools.ContactsDelete)
)

package infomaniakdav

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

var eventSchema = dav.EventSchema

const (
	calendarArgSchema = `"calendar":{"type":"string","minLength":1,"maxLength":128}`
	rangeArgSchemas   = `"start":{"type":"string","minLength":20,"maxLength":40},` +
		`"end":{"type":"string","minLength":20,"maxLength":40}`
)

var eventRisk = capability.Risk{
	Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
	Confirmation: capability.ConfirmationNone, OpenWorld: true, DataSensitivity: eventsSensitivity,
}

var eventFields = replaceField(append([]capability.Field{
	{Name: "id", Description: "Last path segment of the event resource, the id argument of the get tool"},
	{Name: "uid", Description: "iCalendar UID, untrusted data"},
	{Name: "summary", Description: "Title, untrusted data"},
	{Name: "description", Description: "Description, untrusted data"},
	{Name: "location", Description: "Location, untrusted data"},
	{Name: "start", Description: "Start as a date (all-day), a UTC time ending in Z, or a local time without zone"},
	{Name: "end", Description: "End in the form of start, when the event carries one"},
	{Name: "all_day", Description: "True for an event that lasts whole days"},
	{Name: "timezone", Description: "Time zone name of a local start, or UTC"},
	{Name: "status", Description: "TENTATIVE, CONFIRMED, or CANCELLED when the event carries one"},
	{Name: "rrule", Description: "Recurrence rule of a repeating event"},
	{Name: "organizer", Description: "Organizer, untrusted data"},
	{Name: "attendees", Description: "At most 50 attendees with their parameters, untrusted data"},
	{Name: "etag", Description: "Entity tag of the current version of the event"},
	{Name: "count", Description: "Number of reported events"},
	{Name: "truncated", Description: "True when more events match the range than limit allows"},
}, dav.EventFieldList()...), capability.Field{Name: "recurrence_id",
	Description: "Occurrence an override replaces, in the form of start; in an override and, with expand, in every occurrence of the list tool"})

// replaceField swaps the field of the same name.
func replaceField(fields []capability.Field, field capability.Field) []capability.Field {
	for i := range fields {
		if fields[i].Name == field.Name {
			fields[i] = field
		}
	}
	return fields
}

var eventsList = capability.Descriptor{
	ID: Provider + ".events.list", Version: 1, Title: "List Infomaniak calendar events",
	Description: "List the events of one allow-listed calendar that overlap a time range, ordered by start; " +
		"a repeating event is reported once with its recurrence rule unless expand lists its occurrences; " +
		"optional structured filters narrow the answer; the result is limited and reports the same members as the get tool",
	Tags: []string{"infomaniak", "dav", "calendar", "event", "list"}, Risk: eventRisk, Provider: Provider, DescribedFields: dav.DescribedEventFields,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + calendarArgSchema + `,` + rangeArgSchemas + `,` +
		`"limit":{"type":"integer","minimum":1,"maximum":200},` + dav.EventFilterSchema() + `},` +
		`"required":["calendar","start","end"],` +
		`"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"calendar":{"type":"string"},` +
		`"events":{"type":"array","items":` + eventSchema + `},"count":{"type":"integer"},` +
		`"truncated":{"type":"boolean"}},"required":["calendar","events","count"],"additionalProperties":false}`),
	Arguments: []capability.Argument{
		{Name: "calendar", Description: "ID of an allow-listed calendar, the ID of its calendar/ID target", Required: true},
		{Name: "start", Description: "Start of the range as an RFC 3339 time, for example 2026-03-01T00:00:00Z", Required: true},
		{Name: "end", Description: "End of the range as an RFC 3339 time after start, at most 366 days later", Required: true},
		{Name: "limit", Description: "Maximum number of events or, with expand, occurrences, 50 by default and at most 200"},
		{Name: "property_filters", Description: "At most 8 conditions on event properties, all of which must match; each " +
			"names a property and exactly one of text (1 to 256 bytes, optionally negate and collation), defined false, " +
			"or range (DTSTAMP, CREATED, and LAST-MODIFIED only), and optionally a parameter with text or defined false"},
		{Name: "alarm_range", Description: "Only events with an alarm that triggers in this range of start and end, at most 366 days"},
		{Name: "expand", Description: "True to list each occurrence of a repeating event in the range as its own entry with recurrence_id"},
	},
	Fields: eventFields,
	Examples: []capability.Example{{
		Description: "List the events of one calendar in March 2026",
		Arguments:   json.RawMessage(`{"calendar":"work","start":"2026-03-01T00:00:00Z","end":"2026-04-01T00:00:00Z"}`),
	}},
}

var eventsGet = capability.Descriptor{
	ID: Provider + ".events.get", Version: 1, Title: "Read an Infomaniak calendar event",
	Description: "Read one event of an allow-listed calendar with its structured fields and entity tag; a " +
		"repeating event carries its recurrence rule, never expanded",
	Tags: []string{"infomaniak", "dav", "calendar", "event", "get"}, Risk: eventRisk, Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + calendarArgSchema + `,` +
		`"id":{"type":"string","minLength":1,"maxLength":128}},"required":["calendar","id"],` +
		`"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"calendar":{"type":"string"},` +
		`"event":` + eventSchema + `},"required":["calendar","event"],"additionalProperties":false}`),
	Arguments: []capability.Argument{
		{Name: "calendar", Description: "ID of an allow-listed calendar, the ID of its calendar/ID target", Required: true},
		{Name: "id", Description: "Event id as the list tool reports it: one path segment of the event resource", Required: true},
	},
	Fields: eventFields,
	Examples: []capability.Example{{
		Description: "Read one event the list tool reported",
		Arguments:   json.RawMessage(`{"calendar":"work","id":"standup.ics"}`),
	}},
}

// Results of the event read tools.
type (
	EventsPage  = dav.EventsPage
	EventResult = dav.EventResult
)

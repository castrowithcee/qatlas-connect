package infomaniakdav

import (
	"encoding/json"
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

const productID = "-//Qatlas//Infomaniak DAV//EN"

const personArgSchema = `{"type":"object","properties":{"address":{"type":"string","minLength":3,"maxLength":254},` +
	`"name":{"type":"string","maxLength":256}},"required":["address"],"additionalProperties":false}`

const eventFieldSchemas = `"summary":{"type":"string","minLength":1,"maxLength":256},` +
	`"description":{"type":"string","maxLength":4096},"location":{"type":"string","maxLength":256},` +
	`"start":{"type":"string","minLength":10,"maxLength":20},"end":{"type":"string","minLength":10,"maxLength":20},` +
	`"all_day":{"type":"boolean"},"timezone":{"type":"string","maxLength":64},` +
	`"rrule":{"type":"string","maxLength":512},` +
	`"status":{"type":"string","enum":["TENTATIVE","CONFIRMED","CANCELLED"]},` +
	`"organizer":` + personArgSchema + `,"attendees":{"type":"array","maxItems":50,"items":` + personArgSchema + `}`

const (
	etagArgSchema = `"etag":{"type":"string","minLength":1,"maxLength":258}`
	idArgSchema   = `"id":{"type":"string","minLength":1,"maxLength":128}`
	writeOutProps = `"calendar":{"type":"string"},"id":{"type":"string"}`
)

func eventWriteRisk(effect capability.Effect, idempotency capability.Idempotency) capability.Risk {
	return capability.Risk{Effect: effect, Idempotency: idempotency,
		Confirmation: capability.ConfirmationRequired, OpenWorld: true, DataSensitivity: eventsSensitivity}
}

var eventFieldArguments = []capability.Argument{
	{Name: "summary", Description: "Title of the event", Required: true},
	{Name: "description", Description: "Description; line breaks are kept"},
	{Name: "location", Description: "Location"},
	{Name: "start", Description: "Start: a date YYYY-MM-DD with all_day, otherwise a local time YYYY-MM-DDTHH:MM:SS with timezone, or a UTC time ending in Z", Required: true},
	{Name: "end", Description: "End in the form of start, after start; with all_day the exclusive end date, one day after start by default; otherwise required"},
	{Name: "all_day", Description: "True for an event that lasts whole days"},
	{Name: "timezone", Description: "IANA time zone name such as Europe/Zurich for a local start and end; omit for UTC times or all-day events"},
	{Name: "rrule", Description: "Recurrence rule without the RRULE: prefix, for example FREQ=WEEKLY;COUNT=10; at most 512 bytes; validated, never expanded"},
	{Name: "status", Description: "TENTATIVE, CONFIRMED, or CANCELLED"},
	{Name: "organizer", Description: "Organizer as {address, name}; the name is optional"},
	{Name: "attendees", Description: "At most 50 attendees as {address, name}; Infomaniak may send each one an invitation"},
}

var calendarArgument = capability.Argument{Name: "calendar", Required: true,
	Description: "ID of an allow-listed calendar, the ID of its calendar/ID target"}

var etagArgument = capability.Argument{Name: "etag", Required: true,
	Description: "Entity tag of the event version to change, as events.get or events.list reports it"}

var eventsCreate = capability.Descriptor{
	ID: Provider + ".events.create", Version: 1, Title: "Create an Infomaniak calendar event",
	Description: "Create one new event in an allow-listed calendar from structured fields. Qatlas Connect builds the " +
		"iCalendar object itself and generates the UID and the resource id; nothing raw comes from an argument. " +
		"One PUT with If-None-Match: * stores it, so no existing event can be replaced. A repeating event is a " +
		"single series, never expanded. Attendees may receive an invitation from Infomaniak. The request is " +
		"never repeated after an unclear result",
	Tags: []string{"infomaniak", "dav", "calendar", "event", "create"}, Provider: Provider,
	Risk: eventWriteRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + calendarArgSchema + `,` + eventFieldSchemas + `,` +
		dav.EventCreateExtraSchemas + `},"required":["calendar","summary","start"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + writeOutProps + `,"uid":{"type":"string"},` +
		`"etag":{"type":"string"},"created":{"type":"boolean"}},"required":["calendar","id","uid","created"],` +
		`"additionalProperties":false}`),
	Arguments: append(append([]capability.Argument{calendarArgument}, eventFieldArguments...),
		dav.EventCreateExtraArguments...),
	Fields: []capability.Field{
		{Name: "id", Description: "Generated resource id, the id argument of the other event tools"},
		{Name: "uid", Description: "Generated iCalendar UID"},
		{Name: "etag", Description: "Entity tag of the new event when Infomaniak reports one"},
		{Name: "created", Description: "True when Infomaniak accepted the event"},
	},
	Examples: []capability.Example{{Description: "Create a one-hour meeting with one attendee",
		Arguments: json.RawMessage(`{"calendar":"work","summary":"Review","start":"2026-03-10T09:00:00",` +
			`"end":"2026-03-10T10:00:00","timezone":"Europe/Zurich","attendees":[{"address":"anna@example.org"}]}`)},
		{Description: "Create a private event with a reminder 15 minutes before the start",
			Arguments: json.RawMessage(`{"calendar":"work","summary":"Dentist","start":"2026-03-10T09:00:00Z",` +
				`"end":"2026-03-10T10:00:00Z","class":"PRIVATE","alarms":[{"trigger":"-PT15M"}]}`)}},
}

var eventsUpdate = capability.Descriptor{
	ID: Provider + ".events.update", Version: 1, Title: "Replace an Infomaniak calendar event",
	Description: "Change one event of an allow-listed calendar by structured fields, bound to its etag. " +
		"Every optional argument the call omits keeps the stored value; an empty value removes it. " +
		"The UID is kept and SEQUENCE is raised, which needs one GET before the single PUT with If-Match. An event " +
		"that holds overrides of single occurrences or more than one event component is refused. A changed etag or a " +
		"failed precondition changes nothing. Attendees may receive an update from Infomaniak. The request is never " +
		"repeated after an unclear result",
	Tags: []string{"infomaniak", "dav", "calendar", "event", "update"}, Provider: Provider,
	Risk: eventWriteRisk(capability.EffectUpdate, capability.IdempotencyIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + calendarArgSchema + `,` + idArgSchema + `,` +
		etagArgSchema + `,` + dav.UpdateSchema(eventFieldSchemas+`,`+dav.EventCreateExtraSchemas) +
		`},"required":["calendar","id","etag","summary","start"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + writeOutProps + `,"uid":{"type":"string"},` +
		`"etag":{"type":"string"},"updated":{"type":"boolean"}},"required":["calendar","id","uid","updated"],` +
		`"additionalProperties":false}`),
	Arguments: slices.Concat([]capability.Argument{calendarArgument,
		{Name: "id", Description: "Event id as the list tool reports it", Required: true}, etagArgument},
		dav.UpdateArguments(slices.Concat(eventFieldArguments, dav.EventCreateExtraArguments))),
	Fields: []capability.Field{
		{Name: "id", Description: "Event id"},
		{Name: "uid", Description: "iCalendar UID of the event, kept"},
		{Name: "etag", Description: "Entity tag of the new version when Infomaniak reports one"},
		{Name: "updated", Description: "True when Infomaniak accepted the event"},
	},
	Examples: []capability.Example{{Description: "Move an event to another day",
		Arguments: json.RawMessage(`{"calendar":"work","id":"standup.ics","etag":"e1","summary":"Standup",` +
			`"start":"2026-03-11T09:00:00","end":"2026-03-11T09:15:00","timezone":"Europe/Zurich"}`)}},
}

var eventsDelete = capability.Descriptor{
	ID: Provider + ".events.delete", Version: 1, Title: "Delete an Infomaniak calendar event",
	Description: "Delete one event of an allow-listed calendar for good, bound to its etag, with one DELETE with " +
		"If-Match. A changed etag deletes nothing. Attendees may be notified by Infomaniak. The request is never " +
		"repeated after an unclear result",
	Tags: []string{"infomaniak", "dav", "calendar", "event", "delete", "permanent"}, Provider: Provider,
	RequiresToolAllowList: true,
	Risk:                  eventWriteRisk(capability.EffectDelete, capability.IdempotencyIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + calendarArgSchema + `,` + idArgSchema + `,` +
		etagArgSchema + `},"required":["calendar","id","etag"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + writeOutProps + `,"deleted":{"type":"boolean"}},` +
		`"required":["calendar","id","deleted"],"additionalProperties":false}`),
	Arguments: []capability.Argument{calendarArgument,
		{Name: "id", Description: "Event id as the list tool reports it", Required: true}, etagArgument},
	Fields: []capability.Field{
		{Name: "id", Description: "Event id"},
		{Name: "deleted", Description: "True when Infomaniak accepted the deletion"},
	},
	Examples: []capability.Example{{Description: "Delete an event",
		Arguments: json.RawMessage(`{"calendar":"work","id":"standup.ics","etag":"e1"}`)}},
}

// WriteResult is the result of the event create, update, and delete tools.
type WriteResult = dav.EventWriteResult

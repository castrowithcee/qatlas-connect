package dav

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// EventsPage is the result of the event list tool.
type EventsPage struct {
	Calendar  string  `json:"calendar"`
	Events    []Event `json:"events"`
	Count     int     `json:"count"`
	Truncated bool    `json:"truncated,omitempty"`
}

// EventResult is the result of the event get tool.
type EventResult struct {
	Calendar string `json:"calendar"`
	Event    Event  `json:"event"`
}

// ContactsPage is the result of the contact list tool.
type ContactsPage struct {
	Addressbook string    `json:"addressbook"`
	Contacts    []Contact `json:"contacts"`
	Count       int       `json:"count"`
	Truncated   bool      `json:"truncated,omitempty"`
}

// ContactResult is the result of the contact get tool.
type ContactResult struct {
	Addressbook string  `json:"addressbook"`
	Contact     Contact `json:"contact"`
}

type eventArguments struct {
	Calendar string `json:"calendar"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Limit    int    `json:"limit"`
	ID       string `json:"id"`

	PropertyFilters []PropertyFilter `json:"property_filters"`
	AlarmRange      *TimeRange       `json:"alarm_range"`
	Expand          bool             `json:"expand"`
}

type contactArguments struct {
	Addressbook string `json:"addressbook"`
	Limit       int    `json:"limit"`
	ID          string `json:"id"`

	PropertyFilters []ContactPropertyFilter `json:"property_filters"`
	Test            string                  `json:"test"`
}

// EventsList lists the events of one allow-listed calendar in a time range.
func (t Tools) EventsList(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "list events"
	input, err := decode[eventArguments](op, raw)
	if err != nil {
		return nil, err
	}
	bound, err := t.allowed(op, resolved, true, input.Calendar)
	if err != nil {
		return nil, err
	}
	from, to, err := ParseRange(op, input.Start, input.End)
	if err != nil {
		return nil, err
	}
	limit, err := listLimit(op, input.Limit)
	if err != nil {
		return nil, err
	}
	filter := EventFilter{Properties: input.PropertyFilters, Alarm: input.AlarmRange, Expand: input.Expand}
	body, err := EventQueryBody(op, from, to, filter)
	if err != nil {
		return nil, err
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	return client.listEvents(ctx, input.Calendar, body, filter, limit)
}

// EventsGet reads one event of an allow-listed calendar.
func (t Tools) EventsGet(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "read event"
	input, err := decode[eventArguments](op, raw)
	if err != nil {
		return nil, err
	}
	bound, err := t.allowed(op, resolved, true, input.Calendar)
	if err != nil {
		return nil, err
	}
	if input.PropertyFilters != nil || input.AlarmRange != nil || input.Expand {
		return nil, provider.Fail(op, "the get tool takes no filter arguments")
	}
	if !t.validObject(input.ID) {
		return nil, provider.Fail(op, "the event id must be one literal path segment as the list tool reports it")
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	return client.getEvent(ctx, input.Calendar, input.ID)
}

// ContactsList lists the contacts of one allow-listed address book.
func (t Tools) ContactsList(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "list contacts"
	input, err := decode[contactArguments](op, raw)
	if err != nil {
		return nil, err
	}
	bound, err := t.allowed(op, resolved, false, input.Addressbook)
	if err != nil {
		return nil, err
	}
	limit, err := listLimit(op, input.Limit)
	if err != nil {
		return nil, err
	}
	filter := ContactFilter{Properties: input.PropertyFilters, Test: input.Test}
	body, err := ContactQueryBody(op, filter)
	if err != nil {
		return nil, err
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	return client.listContacts(ctx, input.Addressbook, body, filter, limit)
}

// ContactsGet reads one contact of an allow-listed address book.
func (t Tools) ContactsGet(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "read contact"
	input, err := decode[contactArguments](op, raw)
	if err != nil {
		return nil, err
	}
	bound, err := t.allowed(op, resolved, false, input.Addressbook)
	if err != nil {
		return nil, err
	}
	if input.PropertyFilters != nil || input.Test != "" {
		return nil, provider.Fail(op, "the get tool takes no filter arguments")
	}
	if !t.validObject(input.ID) {
		return nil, provider.Fail(op, "the contact id must be one literal path segment as the list tool reports it")
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	return client.getContact(ctx, input.Addressbook, input.ID)
}

func (c *Client) listEvents(ctx context.Context, calendar, body string, filter EventFilter, limit int) (*EventsPage, error) {
	const op = "list events"
	base, resources, err := c.report(ctx, op, true, calendar, body, filter.UsesCollation())
	if err != nil {
		return nil, err
	}
	page := &EventsPage{Calendar: calendar, Events: []Event{}}
	seen := map[string]bool{}
	for i := range resources {
		id, err := c.childID(op, resources[i].Href, base)
		if err != nil {
			return nil, err
		}
		if id == "" {
			continue
		}
		if c.Failure(&resources[i], op) != nil {
			continue
		}
		page.Events = addEvents(page.Events, seen, id, c.Server.ETagOf(resources[i].Text[KeyETag]), &resources[i], filter.Expand)
	}
	sort.Slice(page.Events, func(i, j int) bool {
		a, b := page.Events[i], page.Events[j]
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.RecurrenceID < b.RecurrenceID
	})
	page.Events, page.Truncated = truncate(page.Events, limit)
	page.Count = len(page.Events)
	return page, nil
}

// addEvents parses the calendar object of one node into events; a node that does not parse adds none.
func addEvents(events []Event, seen map[string]bool, id, etag string, r *Resource, expand bool) []Event {
	if expand {
		// An expanded resource holds one VEVENT per occurrence; id and recurrence_id identify one.
		occurrences, err := ParseOccurrences(r.Text[KeyCalendar])
		if err != nil {
			return events
		}
		for _, event := range occurrences {
			key := id + "\x00" + event.RecurrenceID
			if seen[key] {
				continue
			}
			seen[key] = true
			event.ID, event.ETag = id, etag
			events = append(events, *event)
		}
		return events
	}
	if seen[id] {
		return events
	}
	seen[id] = true
	event, err := ParseEvent(r.Text[KeyCalendar], true)
	if err != nil {
		return events
	}
	event.ID, event.ETag = id, etag
	return append(events, *event)
}

func (c *Client) getEvent(ctx context.Context, calendar, id string) (*EventResult, error) {
	const op = "read event"
	data, header, _, err := c.object(ctx, op, true, calendar, id)
	if err != nil {
		return nil, err
	}
	event, err := ParseEvent(string(data), true)
	if err != nil {
		return nil, provider.InvalidResponse(op, c.Server.subject()+" returned an event that is not a valid iCalendar object")
	}
	event.ID = id
	event.ETag = c.Server.ETagOf(header.Get("ETag"))
	return &EventResult{Calendar: calendar, Event: *event}, nil
}

func (c *Client) listContacts(ctx context.Context, book, body string, filter ContactFilter, limit int) (*ContactsPage, error) {
	const op = "list contacts"
	base, resources, err := c.report(ctx, op, false, book, body, filter.UsesCollation())
	if err != nil {
		return nil, err
	}
	page := &ContactsPage{Addressbook: book, Contacts: []Contact{}}
	seen := map[string]bool{}
	for i := range resources {
		id, err := c.childID(op, resources[i].Href, base)
		if err != nil {
			return nil, err
		}
		if id == "" {
			continue
		}
		if c.Failure(&resources[i], op) != nil || seen[id] {
			continue
		}
		seen[id] = true
		contact, err := ParseContact(resources[i].Text[KeyAddress], true)
		if err != nil {
			continue
		}
		if len(contact.Emails) > 0 {
			contact.Email = contact.Emails[0].Value
		}
		contact.ID = id
		contact.ETag = c.Server.ETagOf(resources[i].Text[KeyETag])
		page.Contacts = append(page.Contacts, *contact)
	}
	sort.Slice(page.Contacts, func(i, j int) bool {
		a, b := page.Contacts[i], page.Contacts[j]
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
	page.Contacts, page.Truncated = truncate(page.Contacts, limit)
	page.Count = len(page.Contacts)
	return page, nil
}

func (c *Client) getContact(ctx context.Context, book, id string) (*ContactResult, error) {
	const op = "read contact"
	data, header, _, err := c.object(ctx, op, false, book, id)
	if err != nil {
		return nil, err
	}
	contact, err := ParseContact(string(data), true)
	if err != nil {
		return nil, provider.InvalidResponse(op, c.Server.subject()+" returned a contact that is not a valid vCard")
	}
	contact.ID = id
	contact.ETag = c.Server.ETagOf(header.Get("ETag"))
	return &ContactResult{Addressbook: book, Contact: *contact}, nil
}

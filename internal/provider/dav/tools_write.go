package dav

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// EventWriteResult is the result of the event create, update, and delete tools.
type EventWriteResult struct {
	Calendar string `json:"calendar"`
	ID       string `json:"id"`
	UID      string `json:"uid,omitempty"`
	ETag     string `json:"etag,omitempty"`
	Created  bool   `json:"created,omitempty"`
	Updated  bool   `json:"updated,omitempty"`
	Deleted  bool   `json:"deleted,omitempty"`
}

// ContactWriteResult is the result of the contact create, update, and delete tools.
type ContactWriteResult struct {
	Addressbook string `json:"addressbook"`
	ID          string `json:"id"`
	UID         string `json:"uid,omitempty"`
	ETag        string `json:"etag,omitempty"`
	Created     bool   `json:"created,omitempty"`
	Updated     bool   `json:"updated,omitempty"`
	Deleted     bool   `json:"deleted,omitempty"`
}

type eventWriteArguments struct {
	Calendar string `json:"calendar"`
	ID       string `json:"id"`
	ETag     string `json:"etag"`
	EventInput
}

type contactWriteArguments struct {
	Addressbook string `json:"addressbook"`
	ID          string `json:"id"`
	ETag        string `json:"etag"`
	ContactInput
}

// writeTarget checks the collection, the object id, and the etag before any secret or request. The noun
// names the object in the messages.
func (t Tools) writeTarget(op, noun string, resolved *config.Resolved, calendars bool, collection, id, etag string,
	withID bool) (Scope, string, error) {
	bound, err := t.allowed(op, resolved, calendars, collection)
	if err != nil || !withID {
		return bound, "", err
	}
	if !t.validObject(id) {
		return bound, "", provider.Fail(op, "the "+noun+" id must be one literal path segment as the list tool reports it")
	}
	normal, ok := NormalETag(etag)
	if !ok {
		return bound, "", provider.Fail(op, "etag must be the entity tag of the "+noun+" as the read tools report it")
	}
	return bound, normal, nil
}

// EventsCreate creates one event in an allow-listed calendar.
func (t Tools) EventsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "create event"
	input, err := decode[eventWriteArguments](op, raw)
	if err != nil {
		return nil, err
	}
	if input.ID != "" || input.ETag != "" {
		return nil, provider.Fail(op, "the id of a new event is generated and takes no etag")
	}
	bound, _, err := t.writeTarget(op, "event", resolved, true, input.Calendar, "", "", false)
	if err != nil {
		return nil, err
	}
	draft, err := NewEventDraft(op, t.ProductID, input.EventInput)
	if err != nil {
		return nil, err
	}
	uid, err := RandomID()
	if err != nil {
		return nil, provider.Fail(op, "an event id could not be generated")
	}
	body, err := draft.Encode(op, uid, 0, time.Now())
	if err != nil {
		return nil, err
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	home, err := client.Home(ctx, op, true)
	if err != nil {
		return nil, err
	}
	id := uid + ".ics"
	header, err := client.mutate(ctx, op, eventKind, methodPut, append(append([]string{}, home...), input.Calendar, id), "", body)
	if err != nil {
		return nil, err
	}
	return &EventWriteResult{Calendar: input.Calendar, ID: id, UID: uid, ETag: client.Server.ETagOf(header.Get("ETag")), Created: true}, nil
}

// EventsUpdate replaces one event of an allow-listed calendar, bound to its etag.
func (t Tools) EventsUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "update event"
	input, err := decode[eventWriteArguments](op, raw)
	if err != nil {
		return nil, err
	}
	bound, etag, err := t.writeTarget(op, "event", resolved, true, input.Calendar, input.ID, input.ETag, true)
	if err != nil {
		return nil, err
	}
	draft, err := NewEventDraft(op, t.ProductID, input.EventInput)
	if err != nil {
		return nil, err
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	data, header, path, err := client.object(ctx, op, true, input.Calendar, input.ID)
	if err != nil {
		return nil, err
	}
	if err := client.Server.requireKind(op, eventKind, data); err != nil {
		return nil, err
	}
	current, err := client.Server.ExistingEventOf(op, data)
	if err != nil {
		return nil, err
	}
	if served := header.Get("ETag"); served != "" && client.Server.ETagOf(served) != etag {
		return nil, errPrecondition(op, "event")
	}
	body, err := draft.Encode(op, current.UID, current.Sequence+1, time.Now())
	if err != nil {
		return nil, err
	}
	out, err := client.mutate(ctx, op, eventKind, methodPut, path, etag, body)
	if err != nil {
		return nil, err
	}
	return &EventWriteResult{Calendar: input.Calendar, ID: input.ID, UID: current.UID, ETag: client.Server.ETagOf(out.Get("ETag")),
		Updated: true}, nil
}

// EventsDelete deletes one event of an allow-listed calendar, bound to its etag.
func (t Tools) EventsDelete(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "delete event"
	input, err := decode[eventWriteArguments](op, raw)
	if err != nil {
		return nil, err
	}
	bound, etag, err := t.writeTarget(op, "event", resolved, true, input.Calendar, input.ID, input.ETag, true)
	if err != nil {
		return nil, err
	}
	if err := t.remove(ctx, op, resolved, secrets, red, bound, eventKind, true, input.Calendar, input.ID, etag); err != nil {
		return nil, err
	}
	return &EventWriteResult{Calendar: input.Calendar, ID: input.ID, Deleted: true}, nil
}

// remove sends the one conditional DELETE of an object. On a generic server a calendar mixes events and
// tasks, so it first reads the object and sends the DELETE only if it is of the expected kind and still
// carries the etag.
func (t Tools) remove(ctx context.Context, op string, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, bound Scope, kind writeKind, calendars bool, collection, id, etag string) error {
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return err
	}
	home, err := client.Home(ctx, op, calendars)
	if err != nil {
		return err
	}
	path := append(append([]string{}, home...), collection, id)
	if client.Server.Generic {
		data, header, _, err := client.object(ctx, op, calendars, collection, id)
		if err != nil {
			return err
		}
		if err := client.Server.requireKind(op, kind, data); err != nil {
			return err
		}
		if served := header.Get("ETag"); served != "" && client.Server.ETagOf(served) != etag {
			return errPrecondition(op, kind.noun)
		}
	}
	_, err = client.mutate(ctx, op, kind, http.MethodDelete, path, etag, "")
	return err
}

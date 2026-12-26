package dav

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// CollectionWriteResult is the result of the calendar and address book create, update, and delete tools.
type CollectionWriteResult struct {
	Calendar    string `json:"calendar,omitempty"`
	Addressbook string `json:"addressbook,omitempty"`
	Created     bool   `json:"created,omitempty"`
	Updated     bool   `json:"updated,omitempty"`
	Deleted     bool   `json:"deleted,omitempty"`
}

type collectionArguments struct {
	Calendar    string  `json:"calendar"`
	Addressbook string  `json:"addressbook"`
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Color       *string `json:"color"`
}

func (a collectionArguments) id(kind collectionKind) string {
	if kind.calendars {
		return a.Calendar
	}
	return a.Addressbook
}

func (k collectionKind) result(id string) *CollectionWriteResult {
	if k.calendars {
		return &CollectionWriteResult{Calendar: id}
	}
	return &CollectionWriteResult{Addressbook: id}
}

// change checks and normalizes the values to write to the limits the list tools read with.
func (a collectionArguments) change(op string, kind collectionKind) (collectionChange, error) {
	var out collectionChange
	if a.Name != nil {
		name, ok := ValidText(strings.TrimSpace(*a.Name), MaxNameLength, false)
		if !ok || name == "" {
			return out, provider.Fail(op, "name must be 1 to 256 bytes of text without control characters")
		}
		out.name = &name
	}
	if a.Description != nil {
		description, ok := ValidText(strings.TrimSpace(*a.Description), MaxDescriptionLength, true)
		if !ok {
			return out, provider.Fail(op, "description must be at most 1024 bytes of plain text")
		}
		out.description = &description
	}
	if a.Color != nil {
		if !kind.calendars || !colorPattern.MatchString(*a.Color) {
			return out, provider.Fail(op, "color must be #RRGGBB or #RRGGBBAA, and only a calendar has one")
		}
		color := strings.ToUpper(*a.Color)
		out.color = &color
	}
	return out, nil
}

// manage decodes the arguments and binds the collection to the allow-list before any secret or request.
func (t Tools) manage(op string, resolved *config.Resolved, kind collectionKind, raw json.RawMessage) (
	collectionArguments, Scope, error) {
	input, err := decode[collectionArguments](op, raw)
	if err != nil {
		return input, Scope{}, err
	}
	bound, err := t.Bind(resolved)
	if err != nil {
		return input, Scope{}, err
	}
	if id := input.id(kind); !ValidCollectionID(id) || !contains(bound.Of(kind.calendars), id) {
		return input, Scope{}, &provider.Error{Class: provider.ClassPermission, Op: op,
			Message: "this connection does not allow this " + kind.noun + "; a person must add the target " +
				kind.prefix + "ID to the connection first"}
	}
	return input, bound, nil
}

// CalendarsCreate creates the allow-listed calendar that does not exist yet.
func (t Tools) CalendarsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	return t.createCollection(ctx, "create calendar", calendarCollection, resolved, secrets, red, raw)
}

// AddressbooksCreate creates the allow-listed address book that does not exist yet.
func (t Tools) AddressbooksCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	return t.createCollection(ctx, "create address book", bookCollection, resolved, secrets, red, raw)
}

// CalendarsUpdate changes the name, description, or color of an allow-listed calendar.
func (t Tools) CalendarsUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	return t.updateCollection(ctx, "change calendar", calendarCollection, resolved, secrets, red, raw)
}

// AddressbooksUpdate changes the name or description of an allow-listed address book.
func (t Tools) AddressbooksUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	return t.updateCollection(ctx, "change address book", bookCollection, resolved, secrets, red, raw)
}

// CalendarsDelete deletes an allow-listed calendar with everything in it.
func (t Tools) CalendarsDelete(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	return t.deleteCollection(ctx, "delete calendar", calendarCollection, resolved, secrets, red, raw)
}

// AddressbooksDelete deletes an allow-listed address book with everything in it.
func (t Tools) AddressbooksDelete(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	return t.deleteCollection(ctx, "delete address book", bookCollection, resolved, secrets, red, raw)
}

func (t Tools) createCollection(ctx context.Context, op string, kind collectionKind, resolved *config.Resolved,
	secrets *secret.Resolver, red *redact.Redactor, raw json.RawMessage) (any, error) {
	input, bound, err := t.manage(op, resolved, kind, raw)
	if err != nil {
		return nil, err
	}
	if input.Name == nil {
		return nil, provider.Fail(op, "name is required")
	}
	change, err := input.change(op, kind)
	if err != nil {
		return nil, err
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	path, found, _, err := client.lookup(ctx, op, kind, input.id(kind))
	if err != nil {
		return nil, err
	}
	if found != nil {
		return nil, provider.Fail(op, "a collection with this id already exists, nothing was created or changed")
	}
	method, body := kind.createRequest(change)
	status, _, err := client.collectionSend(ctx, op, kind, method, path, body)
	if err != nil {
		return nil, err
	}
	if status != http.StatusCreated {
		return nil, provider.InvalidResponse(op, client.Server.subject()+
			" did not confirm the "+kind.noun+" with all its properties"+writeUncertain)
	}
	out := kind.result(input.id(kind))
	out.Created = true
	return out, nil
}

func (t Tools) updateCollection(ctx context.Context, op string, kind collectionKind, resolved *config.Resolved,
	secrets *secret.Resolver, red *redact.Redactor, raw json.RawMessage) (any, error) {
	input, bound, err := t.manage(op, resolved, kind, raw)
	if err != nil {
		return nil, err
	}
	change, err := input.change(op, kind)
	if err != nil {
		return nil, err
	}
	if change == (collectionChange{}) {
		return nil, provider.Fail(op, "name, description, or color of a calendar is required")
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	path, _, _, err := client.existing(ctx, op, kind, input.id(kind))
	if err != nil {
		return nil, err
	}
	status, data, err := client.collectionSend(ctx, op, kind, methodProppatch, path, kind.patchBody(change))
	if err != nil {
		return nil, err
	}
	if status != http.StatusMultiStatus {
		return nil, provider.InvalidResponse(op, client.Server.subject()+
			" answered the change with an unexpected status"+writeUncertain)
	}
	if err := client.patchResult(op, data, path, change); err != nil {
		return nil, err
	}
	out := kind.result(input.id(kind))
	out.Updated = true
	return out, nil
}

func (t Tools) deleteCollection(ctx context.Context, op string, kind collectionKind, resolved *config.Resolved,
	secrets *secret.Resolver, red *redact.Redactor, raw json.RawMessage) (any, error) {
	input, bound, err := t.manage(op, resolved, kind, raw)
	if err != nil {
		return nil, err
	}
	if input.Name == nil {
		return nil, provider.Fail(op, "name is required: the current display name, empty if there is none")
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	path, found, isDefault, err := client.existing(ctx, op, kind, input.id(kind))
	if err != nil {
		return nil, err
	}
	if isDefault {
		return nil, provider.Fail(op, "the server marks this as the default calendar, which is never deleted")
	}
	if current := Clean(found.Text[KeyName], MaxNameLength); current != *input.Name {
		return nil, nameMismatch(op, kind, current)
	}
	status, _, err := client.collectionSend(ctx, op, kind, http.MethodDelete, path, "")
	if err != nil {
		return nil, err
	}
	// A 207 reports members that could not be deleted.
	if status != http.StatusNoContent && status != http.StatusOK {
		return nil, provider.InvalidResponse(op, client.Server.subject()+
			" did not confirm the deletion, it may be incomplete"+writeUncertain)
	}
	out := kind.result(input.id(kind))
	out.Deleted = true
	return out, nil
}

// nameMismatch refuses a delete whose confirmed name is not the current one. The name is server text, so it
// stays out of the message.
func nameMismatch(op string, kind collectionKind, current string) error {
	failure := provider.Fail(op, "name is not the current display name of this "+kind.noun+
		", nothing was deleted; the current one is in the provider field, ask again with it")
	if current == "" {
		failure.Message = "this " + kind.noun + " has no display name, nothing was deleted; ask again with an empty name"
		return failure
	}
	failure.Original = &provider.Original{Status: http.StatusMultiStatus,
		Entries: []provider.OriginalEntry{{Type: "displayname", Message: current}}}
	return failure
}

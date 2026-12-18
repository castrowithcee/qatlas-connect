package dav

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// ContactsCreate creates one contact in an allow-listed address book.
func (t Tools) ContactsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "create contact"
	input, err := decode[contactWriteArguments](op, raw)
	if err != nil {
		return nil, err
	}
	if input.ID != "" || input.ETag != "" {
		return nil, provider.Fail(op, "the id of a new contact is generated and takes no etag")
	}
	bound, _, err := t.writeTarget(op, "contact", resolved, false, input.Addressbook, "", "", false)
	if err != nil {
		return nil, err
	}
	card, err := NewContactCard(op, input.ContactInput)
	if err != nil {
		return nil, err
	}
	uid, err := RandomID()
	if err != nil {
		return nil, provider.Fail(op, "a contact id could not be generated")
	}
	body, err := EncodeContact(op, card, uid)
	if err != nil {
		return nil, err
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	home, err := client.Home(ctx, op, false)
	if err != nil {
		return nil, err
	}
	id := uid + ".vcf"
	header, err := client.mutate(ctx, op, contactKind, methodPut,
		append(append([]string{}, home...), input.Addressbook, id), "", body)
	if err != nil {
		return nil, err
	}
	return &ContactWriteResult{Addressbook: input.Addressbook, ID: id, UID: uid, ETag: client.Server.ETagOf(header.Get("ETag")),
		Created: true}, nil
}

// ContactsUpdate replaces one contact of an allow-listed address book, bound to its etag.
func (t Tools) ContactsUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "update contact"
	input, err := decode[contactWriteArguments](op, raw)
	if err != nil {
		return nil, err
	}
	bound, etag, err := t.writeTarget(op, "contact", resolved, false, input.Addressbook, input.ID, input.ETag, true)
	if err != nil {
		return nil, err
	}
	card, err := NewContactCard(op, input.ContactInput)
	if err != nil {
		return nil, err
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	data, header, path, err := client.object(ctx, op, false, input.Addressbook, input.ID)
	if err != nil {
		return nil, err
	}
	uid, err := client.Server.StoredContactUID(op, data)
	if err != nil {
		return nil, err
	}
	if served := header.Get("ETag"); served != "" && client.Server.ETagOf(served) != etag {
		return nil, errPrecondition(op, contactKind.noun)
	}
	body, err := EncodeContact(op, card, uid)
	if err != nil {
		return nil, err
	}
	out, err := client.mutate(ctx, op, contactKind, methodPut, path, etag, body)
	if err != nil {
		return nil, err
	}
	return &ContactWriteResult{Addressbook: input.Addressbook, ID: input.ID, UID: uid, ETag: client.Server.ETagOf(out.Get("ETag")),
		Updated: true}, nil
}

// ContactsDelete deletes one contact of an allow-listed address book, bound to its etag.
func (t Tools) ContactsDelete(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "delete contact"
	input, err := decode[contactWriteArguments](op, raw)
	if err != nil {
		return nil, err
	}
	bound, etag, err := t.writeTarget(op, "contact", resolved, false, input.Addressbook, input.ID, input.ETag, true)
	if err != nil {
		return nil, err
	}
	if err := t.remove(ctx, op, resolved, secrets, red, bound, contactKind, false, input.Addressbook, input.ID, etag); err != nil {
		return nil, err
	}
	return &ContactWriteResult{Addressbook: input.Addressbook, ID: input.ID, Deleted: true}, nil
}

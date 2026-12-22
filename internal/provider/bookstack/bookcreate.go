package bookstack

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var booksCreate = capability.Descriptor{
	ID: Provider + ".books.create", Version: 1, Title: "Create a BookStack book",
	Description: "Create one book with an optional description, tags, and default page template. Not available " +
		"for a connection with targets, because a new book would lie outside them. local_path adds a cover image " +
		"in the same request; only then the connection must release a directory for reading",
	Tags: []string{"knowledge", "books", "bookstack", "create"}, Provider: Provider,
	Risk:         bookWriteRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	InputSchema:  json.RawMessage(`{"type":"object","properties":{"name":{"type":"string","minLength":1,"maxLength":255},` + containerProperties + `,"default_template_id":{"type":"integer","minimum":1},"` + localfile.LocalPathArgument + `":` + localfile.LocalPathSchema + `},"required":["name"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(bookWriteOutput),
	Arguments: []capability.Argument{
		{Name: "name", Description: "Book title, 1 to 255 characters", Required: true},
		{Name: "description", Description: "Plain description, at most 1900 characters; mutually exclusive with description_html"},
		{Name: "description_html", Description: "Description as HTML, at most 2000 characters; mutually exclusive with description"},
		{Name: "tags", Description: "At most 50 tags as name and value pairs, each at most 255 characters"},
		{Name: "default_template_id", Description: "Identifier of a template page used for new pages of the book"},
		createCoverArgument,
	},
	Fields: bookWriteFields,
	Examples: []capability.Example{{Description: "Create a book with a cover image",
		Arguments: json.RawMessage(`{"name":"Handbook","local_path":"~/uploads/cover.png"}`)}},
}

func invokeBooksCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	_, input, err := decodeContainer(raw, "create book")
	if err != nil {
		return nil, err
	}
	if input.Name == "" {
		return nil, invalidRequest("name is required")
	}
	if err := input.validate(); err != nil {
		return nil, err
	}
	bound, err := boundScope(resolved)
	if err != nil {
		return nil, err
	}
	if bound.bound() {
		return nil, bookCreateRefusal(bound)
	}
	if err := bound.checkTemplate(input); err != nil {
		return nil, err
	}
	if input.Cover, err = openCreateCover(ctx, resolved, raw, "create book"); err != nil {
		return nil, err
	}
	if input.Cover != nil {
		defer input.Cover.Close()
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.CreateBook(ctx, input)
}

func bookCreateRefusal(s scope) error {
	return invalidRequest("a connection bound to " + s.boundTo() + " cannot create books, a new book would lie outside them")
}

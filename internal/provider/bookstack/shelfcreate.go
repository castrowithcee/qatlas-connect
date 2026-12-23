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

var shelvesCreate = capability.Descriptor{
	ID: Provider + ".shelves.create", Version: 1, Title: "Create a BookStack shelf",
	Description: "Create one shelf with an optional description, tags, and an ordered list of books. Shelves span " +
		"the whole instance, so a connection with targets cannot use this tool. local_path adds a cover image in " +
		"the same request; only then the connection must release a directory for reading",
	Tags: []string{"knowledge", "shelves", "bookstack", "create"}, Provider: Provider,
	Risk:         bookWriteRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	InputSchema:  json.RawMessage(`{"type":"object","properties":{"name":{"type":"string","minLength":1,"maxLength":255},` + shelfWriteProperties + `,"` + localfile.LocalPathArgument + `":` + localfile.LocalPathSchema + `},"required":["name"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(shelfWriteOutput),
	Arguments: []capability.Argument{
		{Name: "name", Description: "Shelf title, 1 to 255 characters", Required: true},
		{Name: "description", Description: "Plain description, at most 1900 characters; mutually exclusive with description_html"},
		{Name: "description_html", Description: "Description as HTML, at most 2000 characters; mutually exclusive with description"},
		{Name: "tags", Description: "At most 50 tags as name and value pairs, each at most 255 characters"},
		{Name: "books", Description: "Identifiers of the books on the shelf in shelf order: at most 500 unique positive integers"},
		createCoverArgument,
	},
	Fields: shelfMetadataFields,
	Examples: []capability.Example{{Description: "Create a shelf with books and a cover image",
		Arguments: json.RawMessage(`{"name":"Handbooks","books":[1,2],"local_path":"~/uploads/cover.png"}`)}},
}

func invokeShelvesCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	_, input, err := decodeShelf(raw, "create shelf")
	if err != nil {
		return nil, err
	}
	if err := requireInstanceScope(resolved, shelvesInstanceWide); err != nil {
		return nil, err
	}
	if input.Name == "" {
		return nil, invalidRequest("name is required")
	}
	if err := input.validate(); err != nil {
		return nil, err
	}
	if input.Cover, err = openCreateCover(ctx, resolved, raw, "create shelf"); err != nil {
		return nil, err
	}
	if input.Cover != nil {
		defer input.Cover.Close()
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.CreateShelf(ctx, input)
}

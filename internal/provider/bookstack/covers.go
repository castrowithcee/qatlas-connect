package bookstack

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var removeCoverArgument = capability.Argument{
	Name: "remove_cover", Description: "true deletes the cover image; false changes nothing"}

const coverFileNote = "Allowed file types are png, jpg, jpeg, gif, and webp, at most 50 MiB, streamed from disk from " +
	"a directory the connection releases for reading. Not idempotent"

// createCoverArgument is optional, so a create tool declares no LocalFiles: that would withhold it from every
// connection without a directory released for reading. localfile refuses the path itself instead.
var createCoverArgument = capability.Argument{Name: localfile.LocalPathArgument, Description: "Cover image, sent with " +
	"the create request: a local png, jpg, jpeg, gif, or webp file of at most 50 MiB, absolute or starting with ~/, " +
	"inside a directory the connection releases for reading"}

var (
	booksSetCover = capability.Descriptor{
		ID: Provider + ".books.set-cover", Version: 1, Title: "Set the cover image of a BookStack book",
		Description: "Set the cover image of one book from a local image file. " + coverFileNote +
			". On a connection with targets the book must be bound or stand on a bound shelf",
		Tags: []string{"knowledge", "books", "bookstack", "update", "cover"}, Provider: Provider,
		LocalFiles:   config.LocalFilesRead,
		Risk:         bookWriteRisk(capability.EffectUpdate, capability.IdempotencyNonIdempotent),
		InputSchema:  json.RawMessage(`{"type":"object","properties":{"id":{"type":"integer","minimum":1},"` + localfile.LocalPathArgument + `":` + localfile.LocalPathSchema + `},"required":["id","` + localfile.LocalPathArgument + `"],"additionalProperties":false}`),
		OutputSchema: json.RawMessage(bookWriteOutput),
		Arguments: []capability.Argument{{Name: "id", Description: "Book identifier", Required: true},
			imageLocalPathArgument},
		Fields: bookWriteFields,
	}

	shelvesSetCover = capability.Descriptor{
		ID: Provider + ".shelves.set-cover", Version: 1, Title: "Set the cover image of a BookStack shelf",
		Description: "Set the cover image of one shelf from a local image file. " + coverFileNote +
			". Shelves span the whole instance, so a connection with targets cannot use this tool",
		Tags: []string{"knowledge", "shelves", "bookstack", "update", "cover"}, Provider: Provider,
		LocalFiles:   config.LocalFilesRead,
		Risk:         bookWriteRisk(capability.EffectUpdate, capability.IdempotencyNonIdempotent),
		InputSchema:  booksSetCover.InputSchema,
		OutputSchema: json.RawMessage(shelfWriteOutput),
		Arguments: []capability.Argument{{Name: "id", Description: "Shelf identifier", Required: true},
			imageLocalPathArgument},
		Fields: shelfMetadataFields,
	}
)

func decodeCover(raw json.RawMessage, op string) (int64, *string, error) {
	var in struct {
		ID        int64   `json:"id"`
		LocalPath *string `json:"local_path"`
	}
	if json.Unmarshal(raw, &in) != nil {
		return 0, nil, providerError(op, "the validated arguments could not be read")
	}
	return in.ID, in.LocalPath, nil
}

// openCreateCover checks and opens the optional cover of a create before any secret; nil without local_path.
func openCreateCover(ctx context.Context, resolved *config.Resolved, raw json.RawMessage, op string) (localfile.UploadFile, error) {
	_, localPath, err := decodeCover(raw, op)
	if err != nil || localPath == nil {
		return nil, err
	}
	if _, err := checkImageFile(localPath, ""); err != nil {
		return nil, err
	}
	return openUpload(ctx, resolved, localPath)
}

// formFields are the fields books and shelves share as Laravel reads them from a multipart body. An empty
// list has no form and is left out, which on a create means the same.
func formFields(name, description, descriptionHTML string, tags *[]tagJSON) [][2]string {
	fields := [][2]string{{"name", name}}
	if description != "" {
		fields = append(fields, [2]string{"description", description})
	}
	if descriptionHTML != "" {
		fields = append(fields, [2]string{"description_html", descriptionHTML})
	}
	if tags != nil {
		for i, tag := range *tags {
			key := "tags[" + strconv.Itoa(i) + "]"
			fields = append(fields, [2]string{key + "[name]", tag.Name}, [2]string{key + "[value]", tag.Value})
		}
	}
	return fields
}

func invokeBooksSetCover(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "set book cover"
	id, localPath, err := decodeCover(raw, op)
	if err != nil {
		return nil, err
	}
	if err := checkID(id, "id"); err != nil {
		return nil, err
	}
	if _, err := checkImageFile(localPath, ""); err != nil {
		return nil, err
	}
	bound, err := boundScope(resolved)
	if err != nil {
		return nil, err
	}
	if err := bound.checkBook(id); err != nil {
		return nil, err
	}
	if err := bound.checkExcluded(bookPrefix, id); err != nil {
		return nil, err
	}
	upload, err := openUpload(ctx, resolved, localPath)
	if err != nil {
		return nil, err
	}
	defer upload.Close()
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	if err := client.requireBook(ctx, id); err != nil {
		return nil, err
	}
	var book bookJSON
	// BookStack takes a multipart body only on POST; _method makes it the update of the book.
	if err := client.sendFile(ctx, op, "/api/books/"+strconv.FormatInt(id, 10), "image",
		[][2]string{{"_method", "PUT"}}, upload, &book, argNames(booksSetCover)); err != nil {
		return nil, err
	}
	return bookWriteObject(book), nil
}

func invokeShelvesSetCover(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "set shelf cover"
	id, localPath, err := decodeCover(raw, op)
	if err != nil {
		return nil, err
	}
	if err := requireInstanceScope(resolved, shelvesInstanceWide); err != nil {
		return nil, err
	}
	if err := checkShelfID(id); err != nil {
		return nil, err
	}
	if err := boundExcluded(resolved, shelfPrefix, id); err != nil {
		return nil, err
	}
	if _, err := checkImageFile(localPath, ""); err != nil {
		return nil, err
	}
	upload, err := openUpload(ctx, resolved, localPath)
	if err != nil {
		return nil, err
	}
	defer upload.Close()
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	var shelf shelfJSON
	if err := client.sendFile(ctx, op, "/api/shelves/"+strconv.FormatInt(id, 10), "image",
		[][2]string{{"_method", "PUT"}}, upload, &shelf, argNames(shelvesSetCover)); err != nil {
		return nil, err
	}
	return shelfWriteObject(shelf), nil
}

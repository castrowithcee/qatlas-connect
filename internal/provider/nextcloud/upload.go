package nextcloud

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Creating and replacing files: the two tools, and the single-request upload from inline content or a local
// file. The chunked upload is in chunked.go.

var filesCreate = fileTimesDescriptor(uploadDescriptor(fileMutationDescriptor("create", capability.EffectCreate, `{"type":"object","properties":{"path":`+pathSchema+`,"content_base64":{"type":"string","maxLength":5592408},"`+localfile.LocalPathArgument+`":`+localfile.LocalPathSchema+`,"modified_at":`+fileTimeSchema+`,"created_at":`+fileTimeSchema+`},"required":["path"],"additionalProperties":false}`), false))
var filesUpdate = uploadDescriptor(fileMutationDescriptor("update", capability.EffectUpdate, `{"type":"object","properties":{"path":`+pathSchema+`,"content_base64":{"type":"string","maxLength":5592408},"`+localfile.LocalPathArgument+`":`+localfile.LocalPathSchema+`,"etag":{"type":"string","minLength":1,"maxLength":1024,"pattern":"[^*\\s\"]","x-form":"the ETag of an existing version, never *"}},"required":["path","etag"],"additionalProperties":false}`), true)

// uploadDescriptor lets create and update take their content from a local file as well; a local upload
// reports only metadata.
func uploadDescriptor(d capability.Descriptor, etag bool) capability.Descriptor {
	action := strings.TrimPrefix(d.ID, Provider+".files.")
	d.LocalFiles = config.LocalFilesRead
	d.Description += "; the content comes from content_base64 up to 4 MiB or from local_path, a file in a directory " +
		"the connection releases for reading, which is then reported by metadata only; a file above 64 MiB is " +
		"uploaded in chunks"
	d.OutputSchema = json.RawMessage(`{"type":"object","properties":{"` + action + `d":{"type":"boolean"},"etag":{"type":"string"},` +
		`"path":{"type":"string"},"name":{"type":"string"},"size":{"type":"integer"},"sha256":{"type":"string"},` +
		`"method":{"type":"string","enum":["single","chunked"]}},` +
		`"required":["` + action + `d"],"additionalProperties":false}`)
	d.Arguments = []capability.Argument{
		{Name: "path", Description: "File relative to the fixed root folder of this connection", Required: true},
		{Name: localfile.ContentArgument, Description: "File content as base64, up to 4 MiB; instead of " + localfile.LocalPathArgument},
		localfile.UploadPathArgument(),
	}
	if etag {
		d.Arguments = append(d.Arguments, capability.Argument{Name: "etag", Description: "Entity tag of the version to replace", Required: true})
	}
	return d
}

const fileTimeSchema = `{"type":"string","maxLength":40,"x-form":"RFC 3339 time, not before 1970-01-02"}`

// minFileTime is the smallest X-OC-MTime and X-OC-CTime Nextcloud accepts, one day after the Unix epoch.
const minFileTime = 24*60*60 + 1

// fileTimesDescriptor adds the two times a new file can be given.
func fileTimesDescriptor(d capability.Descriptor) capability.Descriptor {
	d.Arguments = append(d.Arguments,
		capability.Argument{Name: "modified_at", Description: "Modification time of the new file as RFC 3339, kept to the second; default now"},
		capability.Argument{Name: "created_at", Description: "Creation time of the new file as RFC 3339, kept to the second"})
	return d
}

// fileTimeHeader turns the given times into the headers that set them on the request that writes the file.
func fileTimeHeader(input contentArguments) (http.Header, error) {
	header := http.Header{}
	for _, t := range []struct {
		name, header string
		value        *string
	}{{"modified_at", "X-OC-MTime", input.ModifiedAt}, {"created_at", "X-OC-CTime", input.CreatedAt}} {
		if t.value == nil {
			continue
		}
		parsed, err := time.Parse(time.RFC3339, *t.value)
		if err != nil || parsed.Unix() < minFileTime {
			return nil, invalidChoice(t.name + " must be an RFC 3339 time, not before 1970-01-02")
		}
		header.Set(t.header, strconv.FormatInt(parsed.Unix(), 10))
	}
	return header, nil
}

func invokeFilesCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor, raw json.RawMessage) (any, error) {
	return invokeUpload(ctx, resolved, secrets, red, raw, "create file", "created", true)
}

func invokeFilesUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor, raw json.RawMessage) (any, error) {
	return invokeUpload(ctx, resolved, secrets, red, raw, "update file", "updated", false)
}

// invokeUpload serves create and update. Exactly one content source is accepted, and a local file is
// opened before the credential is resolved.
func invokeUpload(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor, raw json.RawMessage, op, key string, create bool) (any, error) {
	var input contentArguments
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, providerError(op, "the validated arguments could not be read")
	}
	match := ""
	if !create {
		match = input.ETag
		if !validETag(match) {
			return nil, providerError(op, "etag is not a usable file version")
		}
	}
	times, err := fileTimeHeader(input)
	if err != nil {
		return nil, err
	}
	if err := preflight(resolved, op, input.Path, uploadGate(create)); err != nil {
		return nil, err
	}
	kind, err := localfile.UploadSource(input.LocalPath, input.Content)
	if err != nil {
		return nil, err
	}
	if kind != localfile.SourceContent {
		return uploadLocal(ctx, resolved, secrets, red, input, op, key, create, times)
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	etag, err := client.PutFile(ctx, op, input.Path, *input.Content, create, match, times)
	if err != nil {
		return nil, err
	}
	return map[string]any{key: true, "etag": etag}, nil
}

// uploadLocal sends a local file, in one request or in chunks. match is empty for a create.
func uploadLocal(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
	input contentArguments, op, key string, create bool, times http.Header) (any, error) {
	match := ""
	if !create {
		match = input.ETag
	}
	rel, err := splitRelative(input.Path)
	if err != nil || len(rel) == 0 {
		return nil, providerError(op, "a file path below the connection root is required")
	}
	upload, err := localfile.OpenUpload(ctx, resolved, *input.LocalPath)
	if err != nil {
		return nil, err
	}
	defer upload.Close()
	chunked := upload.FileSize() > maxPathUploadBytes
	if chunked && chunkCount(upload.FileSize()) > maxChunks {
		return nil, providerError(op, "the local file needs more chunks than one Nextcloud upload allows")
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	method := "single"
	var etag string
	if chunked {
		method = "chunked"
		etag, err = client.uploadChunked(ctx, op, rel, upload, create, match, times)
	} else {
		etag, err = client.putStream(ctx, op, rel, upload, create, match, times)
	}
	if err != nil {
		return nil, err
	}
	sum, ok := upload.SHA256()
	if !ok {
		return nil, providerError(op, "the local file changed while it was read")
	}
	return map[string]any{key: true, "etag": etag, "path": input.Path, "name": rel[len(rel)-1],
		"size": upload.FileSize(), "sha256": sum, "method": method}, nil
}

func (c *Client) PutFile(ctx context.Context, op, path, encoded string, create bool, match string,
	times http.Header) (string, error) {
	rel, err := splitRelative(path)
	if err != nil || len(rel) == 0 {
		return "", providerError(op, "a file path below the connection root is required")
	}
	if err := uploadGate(create)(c.scope, op, rel); err != nil {
		return "", err
	}
	content, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(content) > maxFileBytes {
		return "", providerError(op, "content_base64 is invalid or exceeds the size limit")
	}
	header := "If-None-Match"
	if !create {
		if !validETag(match) {
			return "", providerError(op, "etag is not a usable file version")
		}
		header = "If-Match"
	}
	response, err := c.webdavWith(ctx, op, http.MethodPut, rel, strings.NewReader(string(content)), header, match, uncertainStored, times)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	return bounded(strings.Trim(response.Header.Get("ETag"), `"`)), nil
}

// putStream sends one PUT with the local file as its body. The result of a failed request is never
// retried.
func (c *Client) putStream(ctx context.Context, op string, rel []string, upload localfile.UploadFile, create bool, match string,
	times http.Header) (string, error) {
	if err := uploadGate(create)(c.scope, op, rel); err != nil {
		return "", err
	}
	var body io.Reader = http.NoBody
	if upload.FileSize() > 0 {
		body = upload
	}
	target := c.requestURL(rel)
	if err := c.guardURLs(op, target); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, body)
	if err != nil {
		return "", providerError(op, "the request could not be built")
	}
	maps.Copy(req.Header, times)
	req.ContentLength = upload.FileSize()
	req.Header.Set("Authorization", c.auth)
	if create {
		req.Header.Set("If-None-Match", "*")
	} else {
		req.Header.Set("If-Match", `"`+strings.Trim(match, `"`)+`"`)
	}
	response, err := c.transferClient().Do(req)
	if err != nil {
		return "", sentTransportError(op, err, uncertainStored)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", sentDAVStatusError(op, response, uncertainStored)
	}
	return bounded(strings.Trim(response.Header.Get("ETag"), `"`)), nil
}

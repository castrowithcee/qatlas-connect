package infomaniakdrive

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var filesReplace = capability.Descriptor{
	ID:      Provider + ".files.replace",
	Version: 1,
	Title:   "Replace a file's content in Infomaniak kDrive",
	Description: "Replace the content of one confirmed existing file of a drive this connection may reach with a new " +
		"version, given its current etag; it never creates a file. The content comes from local_path or inline from " +
		"content_base64 up to 4 MiB. Files up to 100 MB go in one request; larger ones use an upload session of " +
		"several chunk requests automatically. A file that changed since the etag was read is not replaced. An " +
		"unclear outcome is never repeated: the result names the client_token (and the session) to check or to " +
		"repeat the same upload",
	Tags:       []string{"infomaniak", "kdrive", "files", "upload", "replace"},
	Risk:       mutationRisk(capability.EffectUpdate),
	Provider:   Provider,
	LocalFiles: config.LocalFilesRead,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"drive_id":` + idSchema + `,"file_id":` +
		objectIDSchema + `,"etag":{"type":"string","pattern":"^([a-fA-F0-9]{16,32}|blank)$"},` + clientTokenProperty +
		contentProperties + `},"required":["drive_id","file_id","etag"],"additionalProperties":false}`),
	OutputSchema: uploadOutputSchema,
	Arguments: []capability.Argument{
		mutationDriveArgument,
		{Name: "file_id", Description: "Existing file whose content is replaced as a new version", Required: true},
		{Name: "etag", Description: "Current etag of the file to replace, from Infomaniak. The replacement is " +
			"refused when the file changed since", Required: true},
		clientTokenArgument,
		localfile.UploadPathArgument(),
		contentArgument,
	},
	Fields: uploadFields("File Infomaniak replaced"),
	Examples: []capability.Example{
		{Description: "Replace the content of one file",
			Arguments: json.RawMessage(`{"drive_id":1,"file_id":43,"etag":"0123456789abcdef","local_path":"~/uploads/report.pdf"}`)},
	},
}

func invokeFilesReplace(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "replace file"
	var input uploadArguments
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, providerError(op, "the validated arguments could not be read")
	}
	if !validObjectID(input.FileID) || input.FileID == rootFileID {
		return nil, invalidRequest("file_id must be a positive integer other than the drive's root")
	}
	if !etagPattern.MatchString(input.Etag) {
		return nil, invalidRequest("etag must be the file's current etag")
	}
	plan := &uploadPlan{driveID: input.DriveID, fileID: input.FileID, etag: input.Etag, token: input.ClientToken}
	return send(ctx, resolved, secrets, red, op, plan, input)
}

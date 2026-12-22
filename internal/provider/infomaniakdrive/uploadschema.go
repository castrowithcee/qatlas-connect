package infomaniakdrive

import (
	"encoding/json"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
)

// The schema parts a new file and a replacement share.
var (
	clientTokenProperty = `"client_token":{"type":"string","minLength":16,"maxLength":36,"pattern":"^[A-Za-z0-9_!-]+$"},`
	contentProperties   = `"` + localfile.LocalPathArgument + `":` + localfile.LocalPathSchema + `,` +
		`"` + localfile.ContentArgument + `":{"type":"string","maxLength":` + strconv.Itoa(maxInlineBase64) + `}`
	uploadOutputSchema = json.RawMessage(`{"type":"object","properties":{"drive_id":{"type":"integer"},` +
		`"file_id":{"type":"integer"},"name":{"type":"string"},"size":{"type":"integer"},"sha256":{"type":"string"},` +
		`"method":{"type":"string","enum":["direct","session"]},"status":{"type":"string","enum":["done","pending"]},` +
		`"client_token":{"type":"string"}},"required":["drive_id","name","size","method","status"],` +
		`"additionalProperties":false}`)
	clientTokenArgument = capability.Argument{Name: "client_token",
		Description: "Optional 16 to 36 character token that makes a repeated direct upload " +
			"return the file of the first one; Qatlas Connect generates it when omitted and reports it. Not available " +
			"for sessions of files above 100 MB"}
	contentArgument = capability.Argument{Name: localfile.ContentArgument,
		Description: "File content as base64, up to 4 MiB; instead of " + localfile.LocalPathArgument}
)

// uploadFields describes the result; fileID says what the file_id of it is.
func uploadFields(fileID string) []capability.Field {
	return []capability.Field{
		{Name: "drive_id", Description: "Drive the file was uploaded to"},
		{Name: "file_id", Description: fileID},
		{Name: "name", Description: "File name Infomaniak reports, untrusted data"},
		{Name: "size", Description: "Number of bytes sent"},
		{Name: "sha256", Description: "SHA-256 of the sent content as hex"},
		{Name: "method", Description: "direct for one request, session for chunks"},
		{Name: "status", Description: "done when Infomaniak saved the file; pending when it accepted the upload and has not finished it"},
		{Name: "client_token", Description: "Token of a direct upload, to repeat it idempotently"},
	}
}

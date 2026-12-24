package imapsmtp

import (
	"encoding/json"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
)

var draftFieldsSchema = `"to":{"type":"array","minItems":1,"maxItems":50,"items":{"type":"string","minLength":3,"maxLength":254}},` +
	`"cc":{"type":"array","maxItems":50,"items":{"type":"string","minLength":3,"maxLength":254}},` +
	`"bcc":{"type":"array","maxItems":50,"items":{"type":"string","minLength":3,"maxLength":254}},` +
	`"subject":{"type":"string","maxLength":256},` +
	`"body":{"type":"string","maxLength":262144},` +
	`"attachments":{"type":"array","maxItems":10,"items":{"type":"object","properties":{` +
	`"name":{"type":"string","minLength":1,"maxLength":255},` +
	`"` + localfile.LocalPathArgument + `":` + localfile.LocalPathSchema + `,` +
	`"` + localfile.ContentArgument + `":{"type":"string","maxLength":` + strconv.Itoa(MaxDraftInlineBase64) + `},` +
	`"content_type":{"type":"string","minLength":3,"maxLength":100}},"additionalProperties":false}}`

var draftFieldArguments = []capability.Argument{
	{Name: "to", Description: "Recipient addresses, 1 to 50 in To, Cc, and Bcc together; plain addresses only, " +
		"without display names", Required: true},
	{Name: "cc", Description: "Cc addresses, plain addresses only"},
	{Name: "bcc", Description: "Bcc addresses, plain addresses only; stored in the draft as a Bcc header"},
	{Name: "subject", Description: "Subject, at most 256 characters, without control characters"},
	{Name: "body", Description: "Plain text of the message as UTF-8, at most 256 KiB"},
	{Name: "attachments", Description: "Up to 10 attachments, together at most 15 MiB decoded; each is an object " +
		"with exactly one of local_path (a file in a directory the connection releases for reading) and " +
		"content_base64 (up to 4 MiB), an optional name (required with content_base64; a file name without a " +
		"path), and an optional content_type as type/subtype (else from the file extension, else " +
		"application/octet-stream)"},
}

var draftResultSchema = `"folder":{"type":"string"},"uidvalidity":{"type":"integer"},"uid":{"type":"integer"},` +
	`"size":{"type":"integer"},"replaced_uid":{"type":"integer"},` +
	`"attachments":{"type":"array","items":{"type":"object","properties":{"name":{"type":"string"},` +
	`"type":{"type":"string"},"size":{"type":"integer"},"sha256":{"type":"string"}},` +
	`"required":["name","type","size","sha256"],"additionalProperties":false}}`

var draftResultFields = []capability.Field{
	{Name: "folder", Description: "The drafts folder the draft was stored in"},
	{Name: "uidvalidity", Description: "UIDVALIDITY of the drafts folder, when the server reports it"},
	{Name: "uid", Description: "UID of the new draft in the drafts folder, when the server reports it"},
	{Name: "size", Description: "Size of the stored message in bytes"},
	{Name: "replaced_uid", Description: "UID of the old draft that drafts.update removed"},
	{Name: "attachments", Description: "Name, type, decoded size, and SHA-256 of each attachment; never its content"},
}

func (v Variant) draftsCreate() capability.Descriptor {
	return capability.Descriptor{
		ID:      v.Provider + ".drafts.create",
		Version: 1,
		Title:   "Create " + v.aMailbox() + " draft",
		Description: "Store one new draft message in the drafts folder of the bound mailbox with one IMAP APPEND and the " +
			"flag \\Draft. The message is built from the typed arguments only: From is the mailbox of the connection, " +
			"Date and Message-ID are generated, the text is quoted-printable UTF-8, and attachments come from " +
			"local_path or content_base64. No header, flag, folder, or raw message comes from an argument, and a " +
			"control character in any header value is refused. The drafts folder is " + v.folderOfTask("drafts") + " " +
			"with the SPECIAL-USE attribute \\Drafts and must be inside the folder targets of the connection. " +
			"Nothing is sent. The answer holds metadata only",
		Tags:                  v.tags("drafts", "create", "attachments", "local"),
		Risk:                  v.mutationRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
		Provider:              v.Provider,
		RequiresToolAllowList: true,
		LocalFiles:            config.LocalFilesRead,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` + draftFieldsSchema + `},` +
			`"required":["to"],"additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{"type":"object","properties":{` + draftResultSchema + `},` +
			`"required":["folder","size","attachments"],"additionalProperties":false}`),
		Arguments: draftFieldArguments,
		Fields:    draftResultFields,
		Examples: []capability.Example{{Description: "Draft a message with one attachment from a released directory",
			Arguments: json.RawMessage(`{"to":["client@example.net"],"subject":"Invoice","body":"Please find the invoice attached.",` +
				`"attachments":[{"local_path":"~/uploads/invoice.pdf"}]}`)}},
	}
}

func (v Variant) draftsUpdate() capability.Descriptor {
	return capability.Descriptor{
		ID:      v.Provider + ".drafts.update",
		Version: 1,
		Title:   "Replace " + v.aMailbox() + " draft",
		Description: "Replace one existing draft of the bound mailbox by a complete new one, built from the same typed " +
			"arguments as drafts.create. IMAP cannot change a message, so the new draft is stored with one APPEND " +
			"and the old draft is then removed with UID EXPUNGE for its UID only; the new draft gets a new UID. The " +
			"server must offer UIDPLUS, checked before anything is written. The message must be in the drafts " +
			"folder and carry the flag \\Draft, otherwise nothing happens. If the removal fails, the error says " +
			"that the new draft exists and the old one may remain",
		Tags:                  v.tags("drafts", "update", "attachments", "local"),
		Risk:                  v.mutationRisk(capability.EffectUpdate, capability.IdempotencyNonIdempotent),
		Provider:              v.Provider,
		RequiresToolAllowList: true,
		LocalFiles:            config.LocalFilesRead,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` + refSchema + `,` + draftFieldsSchema + `},` +
			`"required":["folder","uid","uidvalidity","to"],"additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{"type":"object","properties":{` + draftResultSchema + `},` +
			`"required":["folder","size","attachments"],"additionalProperties":false}`),
		Arguments: append(append([]capability.Argument{}, refArguments...), draftFieldArguments...),
		Fields:    draftResultFields,
		Examples: []capability.Example{{Description: "Replace a draft",
			Arguments: json.RawMessage(`{"folder":"Drafts","uid":12,"uidvalidity":1700000000,"to":["client@example.net"],` +
				`"subject":"Invoice","body":"Corrected text."}`)}},
	}
}

func (v Variant) draftsDelete() capability.Descriptor {
	return capability.Descriptor{
		ID:      v.Provider + ".drafts.delete",
		Version: 1,
		Title:   "Remove " + v.aMailbox() + " draft for good",
		Description: "Remove exactly one draft of the bound mailbox permanently; it cannot be restored. The message must " +
			"be in the drafts folder (" + v.folderOfTask("drafts") + " \\Drafts) and carry the flag \\Draft, otherwise " +
			"nothing happens, so no other message can be removed with this tool. It is marked deleted and removed " +
			"with UID EXPUNGE for its UID only. The server must offer UIDPLUS",
		Tags:                  v.tags("drafts", "delete", "permanent"),
		Risk:                  v.mutationRisk(capability.EffectDelete, capability.IdempotencyNonIdempotent),
		Provider:              v.Provider,
		RequiresToolAllowList: true,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` + refSchema + `},` +
			`"required":["folder","uid","uidvalidity"],"additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{"type":"object","properties":{` + messageStateSchema + `},` +
			`"required":["folder","uidvalidity","uid"],"additionalProperties":false}`),
		Arguments: refArguments,
		Fields:    messageStateFields,
		Examples: []capability.Example{{Description: "Remove a draft",
			Arguments: json.RawMessage(`{"folder":"Drafts","uid":12,"uidvalidity":1700000000}`)}},
	}
}

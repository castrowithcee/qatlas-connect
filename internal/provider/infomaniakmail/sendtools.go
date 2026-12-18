package infomaniakmail

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

var sendFieldArguments = func() []capability.Argument {
	out := append([]capability.Argument{}, draftFieldArguments...)
	for i := range out {
		if out[i].Name == "bcc" {
			out[i].Description = "Bcc addresses, plain addresses only; they travel only as envelope recipients " +
				"and appear in no header of the sent message or of its copy"
		}
	}
	return append(out,
		capability.Argument{Name: "in_reply_to", Description: "Message-ID of the message this one replies to, as " +
			"<id@host>; makes the message a reply. Take it from the message_id of messages.get"},
		capability.Argument{Name: "references", Description: "Up to 20 Message-IDs of the conversation as <id@host>, " +
			"oldest first; needs in_reply_to; defaults to in_reply_to alone"})
}()

var sendResultSchema = `"message_id":{"type":"string"},"recipients":{"type":"integer"},"size":{"type":"integer"},` +
	`"copy_stored":{"type":"boolean"},"sent_folder":{"type":"string"},"sent_uidvalidity":{"type":"integer"},` +
	`"sent_uid":{"type":"integer"},"note":{"type":"string"},"draft_kept":{"type":"boolean"},` +
	`"attachments":{"type":"array","items":{"type":"object","properties":{"name":{"type":"string"},` +
	`"type":{"type":"string"},"size":{"type":"integer"},"sha256":{"type":"string"}},` +
	`"required":["name","type","size","sha256"],"additionalProperties":false}}`

var sendResultFields = []capability.Field{
	{Name: "message_id", Description: "Message-ID of the sent message"},
	{Name: "recipients", Description: "Envelope recipients: To, Cc, and Bcc together, without duplicates"},
	{Name: "size", Description: "Size of the sent message in bytes"},
	{Name: "copy_stored", Description: "Whether the copy in the Sent folder was stored; the message is sent either way"},
	{Name: "sent_folder", Description: "The Sent folder the copy was stored in"},
	{Name: "sent_uidvalidity", Description: "UIDVALIDITY of the Sent folder, when the server reports it"},
	{Name: "sent_uid", Description: "UID of the copy in the Sent folder, when the server reports it"},
	{Name: "note", Description: "Set when the message was sent but its copy is not confirmed"},
	{Name: "draft_kept", Description: "True for drafts.send: the draft still exists and is not marked as sent"},
	{Name: "attachments", Description: "Name, type, decoded size, and SHA-256 of each attachment; never its content"},
}

const sendDescription = "The message is submitted over SMTP to the fixed host mail.infomaniak.com on port 587 with " +
	"mandatory STARTTLS and a verified certificate; the login is the mailbox address and password of the connection, " +
	"sent only after TLS. From is the mailbox of the connection, which must be inside the sender targets when " +
	"there are any, and is also the envelope sender. Recipients are the typed to, cc, and bcc only (at most 50 " +
	"together); bcc appears in no header. The message has exactly one DATA transfer and is never repeated: a " +
	"failure before its end means nothing was sent, a refusal after it means the server declined it, and any " +
	"unclear answer after it is reported as maybe sent. After a successful submission a copy is stored with " +
	"APPEND and the flag \\Seen in the one folder the server marks \\Sent (SPECIAL-USE), which must be inside " +
	"the folder targets and is checked before anything is sent; a failed copy is reported, never repeated, and " +
	"does not undo the sent message. The answer holds metadata only"

var messagesSend = capability.Descriptor{
	ID:      Provider + ".messages.send",
	Version: 1,
	Title:   "Send an Infomaniak mailbox message",
	Description: "Send one new message or reply from the bound mailbox, built from the typed arguments only (text " +
		"and attachments from local_path or content_base64, optional reply headers In-Reply-To and References as " +
		"validated Message-IDs; Date and Message-ID are generated). " + sendDescription,
	Tags:                  []string{"infomaniak", "mail", "messages", "send", "smtp", "attachments", "local"},
	Risk:                  mailMutationRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider:              Provider,
	RequiresToolAllowList: true,
	LocalFiles:            config.LocalFilesRead,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + draftFieldsSchema + `,` +
		`"in_reply_to":{"type":"string","minLength":5,"maxLength":403},` +
		`"references":{"type":"array","maxItems":20,"items":{"type":"string","minLength":5,"maxLength":403}}},` +
		`"required":["to"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + sendResultSchema + `},` +
		`"required":["message_id","recipients","size","copy_stored","attachments"],"additionalProperties":false}`),
	Arguments: sendFieldArguments,
	Fields:    sendResultFields,
	Examples: []capability.Example{{Description: "Reply to a message",
		Arguments: json.RawMessage(`{"to":["client@example.net"],"subject":"Re: Invoice","body":"Thank you.",` +
			`"in_reply_to":"<abc123@example.net>"}`)}},
}

var draftsSend = capability.Descriptor{
	ID:      Provider + ".drafts.send",
	Version: 1,
	Title:   "Send an Infomaniak mailbox draft",
	Description: "Send one existing draft of the bound mailbox. The draft must be in the drafts folder (the one " +
		"folder the server marks \\Drafts) and carry the flag \\Draft, otherwise nothing happens. It is never sent " +
		"raw: it is read with BODY.PEEK and checked, and only a draft in the structure drafts.create and " +
		"messages.send write is accepted: only the headers From, To, Cc, Bcc, Subject, Date, Message-ID, " +
		"In-Reply-To, References, MIME-Version, Content-Type, and Content-Transfer-Encoding, one plain text part " +
		"and base64 attachments, 7-bit content, and From equal to the mailbox of the connection. Any other draft " +
		"is refused. The headers are rewritten from the checked values, the Bcc header is removed, and Date is " +
		"set to now. The draft is not deleted or changed afterwards and stays in the drafts folder, so sending " +
		"it again needs another confirmed call. " + sendDescription,
	Tags:                  []string{"infomaniak", "mail", "drafts", "send", "smtp"},
	Risk:                  mailMutationRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider:              Provider,
	RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + refSchema + `},` +
		`"required":["folder","uid","uidvalidity"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + sendResultSchema + `},` +
		`"required":["message_id","recipients","size","copy_stored","attachments"],"additionalProperties":false}`),
	Arguments: refArguments,
	Fields:    sendResultFields,
	Examples: []capability.Example{{Description: "Send a draft",
		Arguments: json.RawMessage(`{"folder":"Drafts","uid":12,"uidvalidity":1700000000}`)}},
}

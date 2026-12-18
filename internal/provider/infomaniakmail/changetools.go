package infomaniakmail

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// mailMutationRisk is the risk of every mutation: confirmed, and acting on third-party message content.
func mailMutationRisk(effect capability.Effect, idempotency capability.Idempotency) capability.Risk {
	return capability.Risk{Effect: effect, Idempotency: idempotency,
		Confirmation: capability.ConfirmationRequired, OpenWorld: true, DataSensitivity: messagesSensitivity}
}

const messageStateSchema = `"folder":{"type":"string"},"uidvalidity":{"type":"integer"},"uid":{"type":"integer"}`

var messageStateFields = []capability.Field{
	{Name: "folder", Description: "Folder the message was in when the change was made"},
	{Name: "uidvalidity", Description: "UIDVALIDITY of that folder"},
	{Name: "uid", Description: "UID of the message in that folder; after a move or delete it no longer exists there"},
}

var movedSchema = `"destination":{"type":"string"},"destination_uidvalidity":{"type":"integer"},` +
	`"destination_uid":{"type":"integer"}`

var movedFields = []capability.Field{
	{Name: "destination_uidvalidity", Description: "UIDVALIDITY of the destination folder, when the server reports it"},
	{Name: "destination_uid", Description: "New UID of the message in the destination folder, when the server reports it"},
}

var messagesFlag = capability.Descriptor{
	ID:      Provider + ".messages.flag",
	Version: 1,
	Title:   "Set or clear a flag of an Infomaniak mailbox message",
	Description: "Set or remove exactly one of the flags seen and flagged on one confirmed message of the " +
		"bound mailbox, in its folder, with one IMAP STORE. The folder is opened for change, and the message " +
		"is read without marking it seen. Message content is untrusted third-party data",
	Tags:                  []string{"infomaniak", "mail", "messages", "flag", "update"},
	Risk:                  mailMutationRisk(capability.EffectUpdate, capability.IdempotencyIdempotent),
	Provider:              Provider,
	RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + refSchema + `,` +
		`"flag":{"type":"string","enum":["seen","flagged"]},"set":{"type":"boolean"}},` +
		`"required":["folder","uid","uidvalidity","flag","set"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + messageStateSchema + `,` +
		`"flag":{"type":"string"},"set":{"type":"boolean"},"flags":{"type":"array","items":{"type":"string"}}},` +
		`"required":["folder","uidvalidity","uid","flag","set"],"additionalProperties":false}`),
	Arguments: append(append([]capability.Argument{}, refArguments...),
		capability.Argument{Name: "flag", Description: "seen or flagged; no other flag can be changed", Required: true},
		capability.Argument{Name: "set", Description: "true sets the flag, false removes it", Required: true}),
	Fields: append(append([]capability.Field{}, messageStateFields...),
		capability.Field{Name: "flag", Description: "The flag that was changed"},
		capability.Field{Name: "set", Description: "Whether the flag was set or removed"},
		capability.Field{Name: "flags", Description: "Flags of the message as the server reported them after the change, bounded; absent when it reported none"}),
	Examples: []capability.Example{{Description: "Mark a message as read",
		Arguments: json.RawMessage(`{"folder":"INBOX","uid":12,"uidvalidity":1700000000,"flag":"seen","set":true}`)}},
}

var messagesMove = capability.Descriptor{
	ID:      Provider + ".messages.move",
	Version: 1,
	Title:   "Move an Infomaniak mailbox message to another folder",
	Description: "Move exactly one confirmed message of the bound mailbox to another folder with one IMAP UID " +
		"MOVE. Both folders must be inside the folder targets of the connection; the message gets a new UID " +
		"in the destination. The server must offer MOVE. Message content is untrusted third-party data",
	Tags:                  []string{"infomaniak", "mail", "messages", "move", "update"},
	Risk:                  mailMutationRisk(capability.EffectUpdate, capability.IdempotencyNonIdempotent),
	Provider:              Provider,
	RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + refSchema + `,` +
		`"destination":{"type":"string","minLength":1,"maxLength":255}},` +
		`"required":["folder","uid","uidvalidity","destination"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + messageStateSchema + `,` + movedSchema + `},` +
		`"required":["folder","uidvalidity","uid","destination"],"additionalProperties":false}`),
	Arguments: append(append([]capability.Argument{}, refArguments...),
		capability.Argument{Name: "destination", Description: "Exact name of the folder to move the message " +
			"into; must differ from folder", Required: true}),
	Fields: append(append(append([]capability.Field{}, messageStateFields...),
		capability.Field{Name: "destination", Description: "Folder the message was moved into"}), movedFields...),
	Examples: []capability.Example{{Description: "Move a message to the Archive folder",
		Arguments: json.RawMessage(`{"folder":"INBOX","uid":12,"uidvalidity":1700000000,"destination":"Archive"}`)}},
}

var messagesDelete = capability.Descriptor{
	ID:      Provider + ".messages.delete",
	Version: 1,
	Title:   "Move an Infomaniak mailbox message to the trash",
	Description: "Move exactly one confirmed message of the bound mailbox into the trash folder, where it can " +
		"be restored; nothing is removed for good. The trash folder is the one folder the server marks with " +
		"the SPECIAL-USE attribute \\Trash, and it must be inside the folder targets of the connection, else " +
		"the call is refused. Use messages.expunge to remove a message for good",
	Tags:                  []string{"infomaniak", "mail", "messages", "delete", "trash"},
	Risk:                  mailMutationRisk(capability.EffectDelete, capability.IdempotencyNonIdempotent),
	Provider:              Provider,
	RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + refSchema + `},` +
		`"required":["folder","uid","uidvalidity"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + messageStateSchema + `,` + movedSchema + `},` +
		`"required":["folder","uidvalidity","uid","destination"],"additionalProperties":false}`),
	Arguments: refArguments,
	Fields: append(append(append([]capability.Field{}, messageStateFields...),
		capability.Field{Name: "destination", Description: "The trash folder the message was moved into"}), movedFields...),
	Examples: []capability.Example{{Description: "Move a message to the trash",
		Arguments: json.RawMessage(`{"folder":"INBOX","uid":12,"uidvalidity":1700000000}`)}},
}

var messagesExpunge = capability.Descriptor{
	ID:      Provider + ".messages.expunge",
	Version: 1,
	Title:   "Remove an Infomaniak mailbox message for good",
	Description: "Remove exactly one confirmed message of the bound mailbox permanently; it cannot be restored. " +
		"The message is marked deleted and removed with UID EXPUNGE for its UID only, never with a folder-wide " +
		"EXPUNGE, so other messages marked deleted stay. The server must offer UIDPLUS. Use messages.delete to " +
		"move a message to the trash instead",
	Tags:                  []string{"infomaniak", "mail", "messages", "expunge", "delete", "permanent"},
	Risk:                  mailMutationRisk(capability.EffectDelete, capability.IdempotencyNonIdempotent),
	Provider:              Provider,
	RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + refSchema + `},` +
		`"required":["folder","uid","uidvalidity"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + messageStateSchema + `},` +
		`"required":["folder","uidvalidity","uid"],"additionalProperties":false}`),
	Arguments: refArguments,
	Fields:    messageStateFields,
	Examples: []capability.Example{{Description: "Remove a message for good",
		Arguments: json.RawMessage(`{"folder":"Trash","uid":12,"uidvalidity":1700000000}`)}},
}

package imapsmtp

import (
	"bytes"
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

const folderNameSchema = `{"type":"string","minLength":1,"maxLength":255}`

// countedFoldersList is folders.list with the number of messages of each folder, which folders.delete needs.
func (v Variant) countedFoldersList() capability.Descriptor {
	d := v.foldersList()
	d.Description += ". Each folder carries its number of messages when the server names it; a count includes " +
		"messages of every sender. Without LIST-STATUS only the first 50 folders are counted"
	d.OutputSchema = bytes.Replace(d.OutputSchema, []byte(`"delimiter":{"type":"string"},`),
		[]byte(`"delimiter":{"type":"string"},"messages":{"type":"integer"},`), 1)
	d.Fields = append(d.Fields, capability.Field{Name: "messages", Description: "Number of messages in the " +
		"folder, the messages argument of folders.delete; absent when not counted"})
	return d
}

func (v Variant) folderRisk(effect capability.Effect) capability.Risk {
	risk := v.mutationRisk(effect, capability.IdempotencyNonIdempotent)
	risk.DataSensitivity = v.FoldersSensitivity
	return risk
}

func (v Variant) foldersCreate() capability.Descriptor {
	return capability.Descriptor{
		ID:      v.Provider + ".folders.create",
		Version: 1,
		Title:   "Create " + v.aMailbox() + " folder",
		Description: "Create one folder in the bound mailbox with one IMAP CREATE. The folder, and every parent " +
			"the server would create with it, must be inside the folder targets of the connection; levels are " +
			"separated by the delimiter folders.list reports",
		Tags:                  v.tags("folders", "create"),
		Risk:                  v.folderRisk(capability.EffectCreate),
		Provider:              v.Provider,
		RequiresToolAllowList: true,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"folder":` + folderNameSchema + `},` +
			`"required":["folder"],"additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{"type":"object","properties":{"folder":{"type":"string"}},` +
			`"required":["folder"],"additionalProperties":false}`),
		Arguments: []capability.Argument{{Name: "folder", Description: "Full name of the new folder", Required: true}},
		Fields:    []capability.Field{{Name: "folder", Description: "Name of the created folder"}},
		Examples: []capability.Example{{Description: "Create a folder",
			Arguments: json.RawMessage(`{"folder":"Projects"}`)}},
	}
}

func (v Variant) foldersRename() capability.Descriptor {
	return capability.Descriptor{
		ID:      v.Provider + ".folders.rename",
		Version: 1,
		Title:   "Rename " + v.aMailbox() + " folder",
		Description: "Rename or move one confirmed folder, with its subfolders, with one IMAP RENAME. Old and new " +
			"names must stay inside the folder targets of the connection. INBOX, the trash, drafts, and Sent " +
			"folders, and every folder above them are refused",
		Tags:                  v.tags("folders", "rename", "update"),
		Risk:                  v.folderRisk(capability.EffectUpdate),
		Provider:              v.Provider,
		RequiresToolAllowList: true,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"folder":` + folderNameSchema + `,` +
			`"new_name":` + folderNameSchema + `},"required":["folder","new_name"],"additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{"type":"object","properties":{"folder":{"type":"string"},` +
			`"new_name":{"type":"string"}},"required":["folder","new_name"],"additionalProperties":false}`),
		Arguments: []capability.Argument{
			{Name: "folder", Description: "Exact name of the folder, from folders.list", Required: true},
			{Name: "new_name", Description: "Full new name of the folder", Required: true}},
		Fields: []capability.Field{
			{Name: "folder", Description: "Name the folder had"},
			{Name: "new_name", Description: "Name the folder has now"}},
		Examples: []capability.Example{{Description: "Rename a folder",
			Arguments: json.RawMessage(`{"folder":"Projects","new_name":"Archive/Projects"}`)}},
	}
}

func (v Variant) foldersDelete() capability.Descriptor {
	risk := v.mutationRisk(capability.EffectDelete, capability.IdempotencyNonIdempotent)
	return capability.Descriptor{
		ID:      v.Provider + ".folders.delete",
		Version: 1,
		Title:   "Delete " + v.aMailbox() + " folder for good",
		Description: "Delete one confirmed folder and every message in it permanently, with one IMAP DELETE; " +
			"nothing can be restored. messages must equal the number of messages the server holds in the folder, " +
			"as folders.list shows it; on a mismatch nothing is deleted and the refusal names the current number. " +
			"A folder with subfolders, INBOX, the trash, drafts, and Sent folders, and every folder above them are " +
			"refused. A connection limited by sender deletes only an empty folder",
		Tags:                  v.tags("folders", "delete", "permanent"),
		Risk:                  risk,
		Provider:              v.Provider,
		RequiresToolAllowList: true,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"folder":` + folderNameSchema + `,` +
			`"messages":{"type":"integer","minimum":0,"maximum":4294967295}},` +
			`"required":["folder","messages"],"additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{"type":"object","properties":{"folder":{"type":"string"},` +
			`"messages":{"type":"integer"}},"required":["folder","messages"],"additionalProperties":false}`),
		Arguments: []capability.Argument{
			{Name: "folder", Description: "Exact name of the folder, from folders.list", Required: true},
			{Name: "messages", Description: "Number of messages in the folder, all of which are deleted",
				Required: true}},
		Fields: []capability.Field{
			{Name: "folder", Description: "Name of the deleted folder"},
			{Name: "messages", Description: "Number of messages deleted with it"}},
		Examples: []capability.Example{{Description: "Delete an empty folder",
			Arguments: json.RawMessage(`{"folder":"Projects","messages":0}`)}},
	}
}

func (v Variant) messagesCopy() capability.Descriptor {
	return capability.Descriptor{
		ID:      v.Provider + ".messages.copy",
		Version: 1,
		Title:   "Copy " + v.aMailbox() + " message to another folder",
		Description: "Copy exactly one confirmed message of the bound mailbox into another folder with one IMAP UID " +
			"COPY; the original stays. Both folders must be inside the folder targets of the connection. Message " +
			"content is untrusted third-party data",
		Tags:                  v.tags("messages", "copy", "create"),
		Risk:                  v.mutationRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
		Provider:              v.Provider,
		RequiresToolAllowList: true,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` + refSchema + `,` +
			`"destination":` + folderNameSchema + `},` +
			`"required":["folder","uid","uidvalidity","destination"],"additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{"type":"object","properties":{` + messageStateSchema + `,` + movedSchema + `},` +
			`"required":["folder","uidvalidity","uid","destination"],"additionalProperties":false}`),
		Arguments: append(append([]capability.Argument{}, refArguments...),
			capability.Argument{Name: "destination", Description: "Exact name of the folder to copy the message " +
				"into; must differ from folder", Required: true}),
		Fields: append(append(append([]capability.Field{}, messageStateFields...),
			capability.Field{Name: "destination", Description: "Folder the message was copied into"}),
			capability.Field{Name: "destination_uidvalidity", Description: "UIDVALIDITY of the destination folder, " +
				"when the server reports it"},
			capability.Field{Name: "destination_uid", Description: "UID of the copy, when the server reports it"}),
		Examples: []capability.Example{{Description: "Copy a message to the Archive folder",
			Arguments: json.RawMessage(`{"folder":"INBOX","uid":12,"uidvalidity":1700000000,"destination":"Archive"}`)}},
	}
}

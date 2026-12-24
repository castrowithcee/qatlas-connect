package imapsmtp

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Variant holds what differs between the providers of the mail tools.
type Variant struct {
	// Provider is the provider ID and the namespace of the tools.
	Provider string
	// Mailbox names the mailbox in the titles.
	Mailbox string
	// Tags lead the tags of every tool.
	Tags []string
	// The data sensitivity classes: folder names, and the third-party content of messages.
	FoldersSensitivity, MessagesSensitivity string
	// Submission opens the description of the sending tools: the SMTP server and the login.
	Submission string
	// NamedFolders says the connection may name the trash, drafts, and sent folders (Service.NamedFolders).
	NamedFolders bool
	// ManageFolders adds the folder changes and messages.copy, and message counts to folders.list.
	ManageFolders bool
}

// Tools are the descriptors of one Variant.
type Tools struct {
	FoldersList, MessagesList, MessagesGet, AttachmentsGet      capability.Descriptor
	MessagesFlag, MessagesMove, MessagesDelete, MessagesExpunge capability.Descriptor
	DraftsCreate, DraftsUpdate, DraftsDelete                    capability.Descriptor
	MessagesSend, DraftsSend                                    capability.Descriptor
	// Only with Variant.ManageFolders; else zero.
	FoldersCreate, FoldersRename, FoldersDelete, MessagesCopy capability.Descriptor
}

// Tools builds the descriptors.
func (v Variant) Tools() Tools {
	tools := Tools{
		FoldersList: v.foldersList(), MessagesList: v.messagesList(), MessagesGet: v.messagesGet(),
		AttachmentsGet: v.attachmentsGet(), MessagesFlag: v.messagesFlag(), MessagesMove: v.messagesMove(),
		MessagesDelete: v.messagesDelete(), MessagesExpunge: v.messagesExpunge(),
		DraftsCreate: v.draftsCreate(), DraftsUpdate: v.draftsUpdate(), DraftsDelete: v.draftsDelete(),
		MessagesSend: v.messagesSend(), DraftsSend: v.draftsSend(),
	}
	if v.ManageFolders {
		tools.FoldersList = v.countedFoldersList()
		tools.FoldersCreate, tools.FoldersRename = v.foldersCreate(), v.foldersRename()
		tools.FoldersDelete, tools.MessagesCopy = v.foldersDelete(), v.messagesCopy()
	}
	return tools
}

// folderOfTask opens the phrase that says which folder is meant for kind; the server's mark follows it.
func (v Variant) folderOfTask(kind string) string {
	if v.NamedFolders {
		return "the folder the connection names as " + kind + "/PATH, else the one folder the server marks"
	}
	return "the one folder the server marks"
}

func (v Variant) aMailbox() string { return withArticle(v.Mailbox) }

func (v Variant) tags(more ...string) []string { return append(append([]string{}, v.Tags...), more...) }

func mailReadRisk(sensitivity string) capability.Risk {
	return capability.Risk{
		Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
		Confirmation: capability.ConfirmationNone, OpenWorld: true, DataSensitivity: sensitivity,
	}
}

// mutationRisk is the risk of every mutation: confirmed, and acting on third-party message content.
func (v Variant) mutationRisk(effect capability.Effect, idempotency capability.Idempotency) capability.Risk {
	return capability.Risk{Effect: effect, Idempotency: idempotency,
		Confirmation: capability.ConfirmationRequired, OpenWorld: true, DataSensitivity: v.MessagesSensitivity}
}

// ServiceFunc yields the Service of one selected connection.
type ServiceFunc func(resolved *config.Resolved) (*Service, error)

type invoker func(*Service, context.Context, *config.Resolved, *secret.Resolver, *redact.Redactor,
	json.RawMessage) (any, error)

// Operations joins every descriptor to its handler on the Service of the call's connection.
func (t Tools) Operations(serviceFor ServiceFunc) []capability.Operation {
	op := func(descriptor capability.Descriptor, invoke invoker) capability.Operation {
		return capability.Operation{Descriptor: descriptor, Handler: func(ctx context.Context,
			resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor, args json.RawMessage) (any, error) {
			service, err := serviceFor(resolved)
			if err != nil {
				return nil, err
			}
			return invoke(service, ctx, resolved, secrets, red, args)
		}}
	}
	operations := []capability.Operation{
		op(t.FoldersList, (*Service).InvokeFoldersList),
		op(t.MessagesList, (*Service).InvokeMessagesList),
		op(t.MessagesGet, (*Service).InvokeMessagesGet),
		op(t.AttachmentsGet, (*Service).InvokeAttachmentsGet),
		op(t.MessagesFlag, (*Service).InvokeMessagesFlag),
		op(t.MessagesMove, (*Service).InvokeMessagesMove),
		op(t.MessagesDelete, (*Service).InvokeMessagesDelete),
		op(t.MessagesExpunge, (*Service).InvokeMessagesExpunge),
		op(t.DraftsCreate, (*Service).InvokeDraftsCreate),
		op(t.DraftsUpdate, (*Service).InvokeDraftsUpdate),
		op(t.DraftsDelete, (*Service).InvokeDraftsDelete),
		op(t.MessagesSend, (*Service).InvokeMessagesSend),
		op(t.DraftsSend, (*Service).InvokeDraftsSend),
	}
	if t.FoldersCreate.ID == "" {
		return operations
	}
	operations[0] = op(t.FoldersList, (*Service).InvokeFoldersListCounted)
	remove := op(t.FoldersDelete, (*Service).InvokeFoldersDelete)
	remove.ConfirmationSummary = folderDeleteSummary
	return append(operations, remove,
		op(t.FoldersCreate, (*Service).InvokeFoldersCreate),
		op(t.FoldersRename, (*Service).InvokeFoldersRename),
		op(t.MessagesCopy, (*Service).InvokeMessagesCopy))
}

// Profiles are the tool profiles of a mail provider.
func (t Tools) Profiles() []config.ToolProfile {
	reading := func(more ...string) []string {
		return append([]string{t.FoldersList.ID, t.MessagesList.ID, t.MessagesGet.ID, t.AttachmentsGet.ID}, more...)
	}
	organise := reading(t.MessagesFlag.ID, t.MessagesMove.ID, t.MessagesDelete.ID)
	folders := ""
	if t.FoldersCreate.ID != "" {
		organise = append(organise, t.FoldersCreate.ID, t.FoldersRename.ID, t.MessagesCopy.ID)
		folders = "; also creates and renames folders and copies a confirmed message; never deletes a folder, " +
			"which only a tools list naming folders.delete allows"
	}
	return []config.ToolProfile{{
		ID: "read", Title: "Read folders, messages, and attachments", Recommended: true,
		Description: "lists the folders of the bound mailbox and the envelopes of its messages, reads one " +
			"message with a bounded text and its attachment list, and reads one attachment inline or into a " +
			"released local file; changes nothing in the mailbox, not even a Seen flag",
		Tools: reading(),
	}, {
		ID: "organise", Title: "Read and organise messages",
		Description: "also sets or clears Seen and Flagged, moves a confirmed message to another folder " +
			"of the connection, and moves a confirmed message to the trash folder; never removes a " +
			"message for good, which only a tools list naming messages.expunge allows" + folders,
		Tools: organise,
	}, {
		ID: "draft", Title: "Read messages and write drafts",
		Description: "reads like the read profile and also creates a draft with attachments from a released " +
			"local directory and replaces a draft by a new one in the drafts folder; sends nothing and cannot " +
			"remove a draft, which only a tools list naming drafts.delete allows",
		Tools: reading(t.DraftsCreate.ID, t.DraftsUpdate.ID),
	}}
}

// TargetMetadata describes the targets of a mail connection; service names the provider in refusals.
func TargetMetadata(service *Service) config.TargetMetadata {
	metadata := config.TargetMetadata{
		Label:    "mailbox, folders, and senders",
		Required: true,
		Multiple: true,
		Description: "exactly one mailbox/ADDRESS target, which is also the IMAP login name, plus an optional, " +
			"repeatable allow-list of folder targets and an optional, repeatable allow-list of " +
			"sender/ADDRESS targets; without a folder target every folder of the mailbox is reachable, and " +
			"without a sender target every sender. A folder outside the list is refused; the sender list is " +
			"applied locally to the parsed From address of every message. Exclusions (folder/PATH, " +
			"folder/PATH/*, sender/ADDRESS) take folders and senders out again and always win; target " +
			"folder/PATH with exclusion folder/PATH/* reaches exactly that folder",
		Kinds: []config.TargetKind{{
			Name:        "mailbox",
			Description: "the one mailbox this connection logs in to; required, exactly one",
			Forms:       []string{"mailbox/ADDRESS"},
			TopNeeds:    "mailbox",
		}, {
			Name:    "folder",
			Parents: []string{"mailbox"},
			Description: "folder/PATH is the folder with that exact name and its subfolders, folder/PATH/* " +
				"only its subfolders; optional, repeatable; no other wildcards; can be excluded in both forms",
			Forms:        []string{"folder/PATH", "folder/PATH/*"},
			ExcludeForms: []string{"folder/PATH", "folder/PATH/*"},
		}, {
			Name: "sender",
			Description: "one sender address whose messages are listed; optional, repeatable; compared " +
				"against the From address of each message, case-insensitively; can be excluded",
			Forms:        []string{"sender/ADDRESS"},
			ExcludeForms: []string{"sender/ADDRESS"},
			Unlisted:     true,
		}},
		Validate:    service.ValidateTarget,
		ValidateSet: func(values []string) error { return service.ValidateTargets(values, nil) },
	}
	if service.LoginRole != "" {
		metadata.Description = strings.Replace(metadata.Description, ", which is also the IMAP login name,", ",", 1)
		metadata.Kinds[0].Description = "the one mailbox address of this connection, used as the sender; required, " +
			"exactly one"
	}
	if service.NamedFolders {
		addNamedFolderKinds(&metadata)
	}
	return metadata
}

func addNamedFolderKinds(metadata *config.TargetMetadata) {
	metadata.Description += ". trash/PATH, drafts/PATH, and sent/PATH, each at most once, name the folder of that " +
		"task where the server does not mark it; they widen nothing, so the folder must be inside the folder targets"
	for _, kind := range namedKinds {
		metadata.Kinds = append(metadata.Kinds, config.TargetKind{
			Name:        kind,
			Parents:     []string{"mailbox"},
			Description: "the " + kind + " folder by its exact name, optional, at most once; widens nothing",
			Forms:       []string{kind + "/PATH"},
			Unlisted:    true,
		})
	}
}

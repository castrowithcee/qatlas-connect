// Package infomaniakmail offers exactly one Infomaniak mailbox over IMAP and SMTP. It declares the tools, their
// texts and schemas, and the targets; package imapsmtp holds the mail logic behind them.
//
// Four confirmed tools change one message, three keep drafts in the drafts folder, and two send. The tools that
// change something are offered only through a connection's tools list.
//
// The connections always go to the fixed host mail.infomaniak.com: IMAP on port 993 with implicit TLS and SMTP
// on port 587 with STARTTLS. No host, port, or TLS switch comes from configuration or from an argument. The
// login is the mailbox address of the connection's mailbox/ADDRESS target together with a mailbox password the
// person created for it; the Infomaniak REST mail API plays no part here.
package infomaniakmail

import (
	"errors"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider/imapsmtp"
	"github.com/castrowithcee/qatlas-kit/ratelimit"
)

// Provider is the provider name used in the configuration and as the operation namespace.
const Provider = "infomaniak.mail"

// The fixed endpoints (https://www.infomaniak.com/en/support/faq/2427/sync-your-emails-across-all-your-devices).
const (
	mailHost = "mail.infomaniak.com"
	// defaultURL is the service endpoint a configuration may name. It is informational only: the mail host is
	// never derived from it.
	defaultURL = "https://" + mailHost
)

// Data sensitivity classes. Folder names are the mailbox's own structure; message envelopes, bodies, and
// attachments are third-party content and untrusted.
const (
	foldersSensitivity  = "infomaniak-mail-folders"
	messagesSensitivity = "infomaniak-mail-messages"
)

// limiters holds the budget of every mailbox login this process has used. Infomaniak documents no request
// budget for IMAP, so there is no proactive spacing; every operation opens exactly one connection and a
// failed login is never retried.
var limiters = ratelimit.NewRegistry(0)

var service = &imapsmtp.Service{
	Name:     "Infomaniak Mail",
	IMAP:     imapsmtp.Server{Host: mailHost, Port: 993},
	SMTP:     imapsmtp.Server{Host: mailHost, Port: 587, Encryption: imapsmtp.StartTLS},
	Limiters: limiters,
}

// validBaseURL accepts only the fixed service endpoint. It exists so a configuration cannot suggest another
// host; the mail host is never taken from it.
func validBaseURL(raw string) error {
	if !strings.EqualFold(strings.TrimRight(strings.TrimSpace(raw), "/"), defaultURL) {
		return errors.New("an Infomaniak Mail service connects to a fixed Infomaniak host; leave base_url out or " +
			"set it to " + defaultURL)
	}
	return nil
}

// Register adds Infomaniak Mail metadata, its connection test, its read operations, its four
// message changes, its three draft changes, and its two sending tools.
func Register(reg *capability.Registry) error {
	if err := reg.RegisterProvider(config.ProviderMetadata{
		ID: Provider, Name: "Infomaniak Mail", FormerIDs: []string{"infomaniakmail"}, RenamedTools: renamedTools, DefaultBaseURL: defaultURL, ValidateBaseURL: validBaseURL,
		DefaultEffects: []config.Effect{config.EffectRead},
		Description: "Infomaniak mailbox over IMAP and SMTP: folders, envelopes, messages, attachments, plus " +
			"confirmed message changes, drafts with attachments, and confirmed sending for one mailbox",
		SecretRoles: []config.SecretRole{{
			Name: imapsmtp.RolePassword,
			Description: "Mailbox password created in the Infomaniak Manager for this mailbox; the login name is " +
				"the mailbox address of the connection's mailbox target",
		}},
		Target: config.TargetMetadata{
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
			Validate:       service.ValidateTarget,
			ValidateSet:    func(values []string) error { return service.ValidateTargets(values, nil) },
			MigrateTargets: migrateTargets,
		},
		Profiles: []config.ToolProfile{{
			ID: "read", Title: "Read folders, messages, and attachments", Recommended: true,
			Description: "lists the folders of the bound mailbox and the envelopes of its messages, reads one " +
				"message with a bounded text and its attachment list, and reads one attachment inline or into a " +
				"released local file; changes nothing in the mailbox, not even a Seen flag",
			Tools: []string{foldersList.ID, messagesList.ID, messagesGet.ID, attachmentsGet.ID},
		}, {
			ID: "organise", Title: "Read and organise messages",
			Description: "also sets or clears Seen and Flagged, moves a confirmed message to another folder " +
				"of the connection, and moves a confirmed message to the trash folder; never removes a " +
				"message for good, which only a tools list naming messages.expunge allows",
			Tools: []string{foldersList.ID, messagesList.ID, messagesGet.ID, attachmentsGet.ID, messagesFlag.ID,
				messagesMove.ID, messagesDelete.ID},
		}, {
			ID: "draft", Title: "Read messages and write drafts",
			Description: "reads like the read profile and also creates a draft with attachments from a released " +
				"local directory and replaces a draft by a new one in the drafts folder; sends nothing and cannot " +
				"remove a draft, which only a tools list naming drafts.delete allows",
			Tools: []string{foldersList.ID, messagesList.ID, messagesGet.ID, attachmentsGet.ID, draftsCreate.ID,
				draftsUpdate.ID},
		}},
	}, service.TestConnection); err != nil {
		return err
	}
	if err := reg.Register(Provider,
		capability.Operation{Descriptor: foldersList, Handler: capability.Handler(service.InvokeFoldersList)},
		capability.Operation{Descriptor: messagesList, Handler: capability.Handler(service.InvokeMessagesList)},
		capability.Operation{Descriptor: messagesGet, Handler: capability.Handler(service.InvokeMessagesGet)},
		capability.Operation{Descriptor: attachmentsGet, Handler: capability.Handler(service.InvokeAttachmentsGet)},
		capability.Operation{Descriptor: messagesFlag, Handler: capability.Handler(service.InvokeMessagesFlag)},
		capability.Operation{Descriptor: messagesMove, Handler: capability.Handler(service.InvokeMessagesMove)},
		capability.Operation{Descriptor: messagesDelete, Handler: capability.Handler(service.InvokeMessagesDelete)},
		capability.Operation{Descriptor: messagesExpunge, Handler: capability.Handler(service.InvokeMessagesExpunge)},
		capability.Operation{Descriptor: draftsCreate, Handler: capability.Handler(service.InvokeDraftsCreate)},
		capability.Operation{Descriptor: draftsUpdate, Handler: capability.Handler(service.InvokeDraftsUpdate)},
		capability.Operation{Descriptor: draftsDelete, Handler: capability.Handler(service.InvokeDraftsDelete)},
		capability.Operation{Descriptor: messagesSend, Handler: capability.Handler(service.InvokeMessagesSend)},
		capability.Operation{Descriptor: draftsSend, Handler: capability.Handler(service.InvokeDraftsSend)},
	); err != nil {
		return err
	}
	return reg.RegisterTargetBrowser(Provider, capability.TargetBrowser{List: service.ListTargets, ResolveURL: imapsmtp.ResolveTargetURL})
}

var mailReadRisk = func(sensitivity string) capability.Risk {
	return capability.Risk{
		Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
		Confirmation: capability.ConfirmationNone, OpenWorld: true, DataSensitivity: sensitivity,
	}
}

// Package infomaniakmail offers exactly one Infomaniak mailbox over IMAP and SMTP. It describes the
// provider; package imapsmtp holds the tools, their texts and schemas, and the mail logic behind them.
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

// The data sensitivity classes and the tools. Folder names are the mailbox's own structure; message envelopes,
// bodies, and attachments are third-party content and untrusted.
var tools = imapsmtp.Variant{
	Provider:            Provider,
	Mailbox:             "Infomaniak mailbox",
	Tags:                []string{"infomaniak", "mail"},
	FoldersSensitivity:  "infomaniak-mail-folders",
	MessagesSensitivity: "infomaniak-mail-messages",
	Submission: "The message is submitted over SMTP to the fixed host " + mailHost + " on port 587 with " +
		"mandatory STARTTLS and a verified certificate; the login is the mailbox address and password of the " +
		"connection, sent only after TLS.",
}.Tools()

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
	target := imapsmtp.TargetMetadata(service)
	target.MigrateTargets = migrateTargets
	if err := reg.RegisterProvider(config.ProviderMetadata{
		ID: Provider, Name: "Infomaniak Mail", DefaultBaseURL: defaultURL, ValidateBaseURL: validBaseURL,
		DefaultEffects: []config.Effect{config.EffectRead},
		Description: "Infomaniak mailbox over IMAP and SMTP: folders, envelopes, messages, attachments, plus " +
			"confirmed message changes, drafts with attachments, and confirmed sending for one mailbox",
		SecretRoles: []config.SecretRole{{
			Name: imapsmtp.RolePassword,
			Description: "Mailbox password created in the Infomaniak Manager for this mailbox; the login name is " +
				"the mailbox address of the connection's mailbox target",
		}},
		Target:   target,
		Profiles: tools.Profiles(),
	}, service.TestConnection); err != nil {
		return err
	}
	always := func(*config.Resolved) (*imapsmtp.Service, error) { return service, nil }
	if err := reg.Register(Provider, tools.Operations(always)...); err != nil {
		return err
	}
	return reg.RegisterTargetBrowser(Provider, capability.TargetBrowser{List: service.ListTargets, ResolveURL: imapsmtp.ResolveTargetURL})
}

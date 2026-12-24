// Package mail offers one mailbox of any provider over IMAP and SMTP with a user name and a password or app
// password. It describes the provider; package imapsmtp holds the tools, their texts and schemas, and the mail
// logic behind them.
//
// The person names the server to receive and the server to send in the service; no argument of a tool sets a
// server, a port, a sender, or a header. The login name is the user name of the credential, the sender the
// address of the connection's mailbox/ADDRESS target. Credentials leave only over TLS with a verified
// certificate, from the start or after a mandatory STARTTLS as the address says.
package mail

import (
	"context"
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/imapsmtp"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/ratelimit"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Provider is the provider name used in the configuration and as the operation namespace.
const Provider = "mail"

const (
	roleUsername = "username"

	purposeReceive = "receive"
	purposeSend    = "send"
)

var tools = imapsmtp.Variant{
	Provider:            Provider,
	Mailbox:             "mailbox",
	Tags:                []string{"mail", "imap"},
	FoldersSensitivity:  "mail-folders",
	MessagesSensitivity: "mail-messages",
	NamedFolders:        true,
	ManageFolders:       true,
	Submission: "The message is submitted over SMTP to the server to send of the service, with TLS from the " +
		"start or mandatory STARTTLS and a verified certificate; the login is the user name and password of the " +
		"connection, sent only after TLS.",
}.Tools()

// limiters holds the budget of every login this process has used. A server documents no request budget, so
// there is no proactive spacing.
var limiters = ratelimit.NewRegistry(0)

// base is the Service without its servers, which each call takes from its connection. It also checks targets.
var base = imapsmtp.Service{Name: "mail server", LoginRole: roleUsername, NamedFolders: true, Limiters: limiters}

var addresses = []config.AddressMetadata{{
	Purpose: purposeReceive,
	Label:   "Server to receive", LabelDE: "Server zum Empfangen",
	Help:   "IMAP server of the mailbox, as your provider names it",
	HelpDE: "IMAP-Server des Postfachs, wie ihn der Anbieter nennt",
	Forms: []config.AddressFormMetadata{
		{Form: config.AddressIMAPS, Port: 993}, {Form: config.AddressIMAPStartTLS, Port: 143},
	},
}, {
	Purpose: purposeSend,
	Label:   "Server to send", LabelDE: "Server zum Senden",
	Help:   "SMTP server for outgoing mail, as your provider names it",
	HelpDE: "SMTP-Server für den Versand, wie ihn der Anbieter nennt",
	Forms: []config.AddressFormMetadata{
		{Form: config.AddressSMTPS, Port: 465}, {Form: config.AddressSMTPStartTLS, Port: 587},
	},
}}

// server reads the address for purpose of a connection. The error never quotes a configured value.
func server(resolved *config.Resolved, declared config.AddressMetadata) (imapsmtp.Server, error) {
	address, ok := resolved.Address(declared.Purpose)
	if !ok || !slices.ContainsFunc(declared.Forms, func(f config.AddressFormMetadata) bool { return f.Form == address.Form }) {
		return imapsmtp.Server{}, provider.Fail("open", "the service of this connection needs a server to receive "+
			"(imaps or imap+starttls) and a server to send (smtps or smtp+starttls)")
	}
	encryption := imapsmtp.ImplicitTLS
	if address.Form == config.AddressIMAPStartTLS || address.Form == config.AddressSMTPStartTLS {
		encryption = imapsmtp.StartTLS
	}
	return imapsmtp.Server{Host: address.Host, Port: address.Port, Encryption: encryption}, nil
}

// serviceFor is the Service of one call. It reads no secret and reaches no server.
func serviceFor(resolved *config.Resolved) (*imapsmtp.Service, error) {
	if resolved == nil {
		return nil, provider.Fail("open", "no connection was selected")
	}
	service := base
	var err error
	if service.IMAP, err = server(resolved, addresses[0]); err != nil {
		return nil, err
	}
	if service.SMTP, err = server(resolved, addresses[1]); err != nil {
		return nil, err
	}
	return &service, nil
}

func listTargets(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
	req config.TargetListRequest) (config.TargetPage, error) {
	service, err := serviceFor(resolved)
	if err != nil {
		return config.TargetPage{}, err
	}
	return service.ListTargets(ctx, resolved, secrets, red, req)
}

func metadata() config.ProviderMetadata {
	return config.ProviderMetadata{
		ID: Provider, Name: "Mail (other provider)", NameDE: "Mail (anderer Anbieter)",
		NoBaseURL: true, Addresses: addresses,
		DefaultEffects: []config.Effect{config.EffectRead},
		Description: "Any mailbox over IMAP and SMTP with a user name and a password or app password: folders, " +
			"messages, attachments, message changes, drafts, and sending",
		SecretRoles: []config.SecretRole{{
			Name:        roleUsername,
			Identifier:  true,
			Description: "User name for the mail login, often the mailbox address",
		}, {
			Name: imapsmtp.RolePassword,
			Description: "Password of the mailbox or, where the provider offers it, an app password, which can " +
				"be revoked on its own",
		}},
		Target:   imapsmtp.TargetMetadata(&base),
		Profiles: tools.Profiles(),
	}
}

// Register adds the metadata, the connection test, the target browser, and the tools.
func Register(reg *capability.Registry) error {
	if err := reg.RegisterProvider(metadata(), TestConnection); err != nil {
		return err
	}
	if err := reg.Register(Provider, tools.Operations(serviceFor)...); err != nil {
		return err
	}
	return reg.RegisterTargetBrowser(Provider, capability.TargetBrowser{List: listTargets,
		ResolveURL: imapsmtp.ResolveTargetURL})
}

package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/web"
)

func newWebCommand(opts *Options, registry *capability.Registry) *cobra.Command {
	return &cobra.Command{
		Use:   "web",
		Short: "Show a local, one-time browser overview of providers, services, credentials, and connections",
		Long: "Web starts a local HTTP server on 127.0.0.1, an OS-assigned port, and prints the URL to couple\n" +
			"a browser with this run. It opens that browser where it can; where it cannot, the URL is the\n" +
			"only output and nothing else is tried.\n\n" +
			"The URL carries a random, one-time access token, valid for a few minutes and good for exactly\n" +
			"one browser. The browser is started on a private file that only this user can read and that leads to\n" +
			"the URL, so the token appears in no process argument; the file is gone once the browser is coupled,\n" +
			"the token expired, or the command ended. Opening the URL couples that browser to this process: the\n" +
			"token is consumed, a session cookie takes its place, and the browser is redirected to an address\n" +
			"without the token, so it never sits in history, a bookmark, or a referrer. A reused or expired token\n" +
			"is refused, and so is every request from a browser that never redeemed one.\n\n" +
			"The coupled browser sees one page: the providers, services, credentials, and connections this\n" +
			"configuration and this build's registry describe, with no secret value ever read or shown, plus\n" +
			"this run's admin status. A future write needs its own, separate admin approval: with an\n" +
			"encrypted vault, either the coupled browser's own masked passphrase form, or, in this terminal\n" +
			"while it stays interactive, pressing enter and then typing the passphrase covertly, the same\n" +
			"hidden way every other management command reads one. A right passphrase approves the coupled\n" +
			"session for the admin session timeout of 'qconnect vault settings' (default 10m idle, renewed by\n" +
			"activity); a timeout of 0s approves exactly the next change and nothing beyond it. A vault with no\n" +
			"passphrase at all needs\n" +
			"no approval beyond coupling, and the page says so.\n\n" +
			"With admin approval active, the coupled browser can also add a credential (keyring, vault, or\n" +
			"env), replace one secret role of an existing keyring or vault credential, and walk a guided setup\n" +
			"from a provider to a saved connection; a stored secret is never shown back, and a connection's own\n" +
			"secrets are only ever typed on its own review page's one and only write. Every page reloads the\n" +
			"configuration fresh, so a change made in this run is visible right away, and a save carries proof\n" +
			"of the exact file it was shown, so a change from elsewhere in the meantime is refused as a\n" +
			"conflict instead of being overwritten.\n\n" +
			"The page of a credential whose provider issues access tokens also gives and revokes its consent,\n" +
			"the way 'qconnect credential consent' and 'qconnect credential revoke' do. The provider sends the\n" +
			"browser back to this run's own address; the consent is stored only while the admin approval that\n" +
			"started it is still active, and the page shows no code or token.\n\n" +
			"The same pages manage payload credentials (forward: true): freely named fields, each value typed\n" +
			"masked, at least 4 characters, never shown or filled in again. The credential's page edits its\n" +
			"description, replaces or removes fields and adds new ones; a connection's page and the guided\n" +
			"setup tick which payload credentials it releases (forward_secrets). Saving a changed list never\n" +
			"approves it: an approved connection stays open until 'qconnect vault approve' or the TUI's Approvals\n" +
			"section approves it, and without an encrypted vault only that list limits the release.\n\n" +
			"Saving a connection over an encrypted, unlocked vault approves that connection alone, by the same\n" +
			"rule the TUI's own guided setup uses: it stays open instead, with a reason, only when it was\n" +
			"already open for something its own form never showed. Unlike the TUI, this never sweeps and\n" +
			"approves any other connection the save happened to newly open; those stay open and 'qconnect vault\n" +
			"approve' or the TUI's Approvals section releases them. The result page then offers the same\n" +
			"connection test the TUI runs, redacted the same way. This run allows no remote access. Ending the\n" +
			"process, with a signal or otherwise, closes the listener and discards the session and any admin\n" +
			"approval; nothing of this run answers again.\n\n" +
			"TUI, CLI, and MCP stay independently usable; this command only adds a local browser view beside\n" +
			"them.",
		Args: noArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			secret.SetLongRunning("web")
			path, err := config.Path(opts.Config)
			if err != nil {
				return err
			}
			store := config.NewStore(path, registry)
			if _, err := store.Load(); err != nil {
				return classifyUserError(err)
			}

			secrets, err := webSecrets(opts)
			if err != nil {
				return err
			}

			svc := manage.New(store, secrets, connlog.SurfaceWeb, opts.Redactor).
				WithTargetSource(targetSource(opts, registry)).
				WithConnectionCheck(connectionCheck(opts, registry)).
				WithConsentSource(registry.OAuth)
			server, err := web.New(func(cfg *config.Config) web.Overview { return buildOverview(registry, cfg) }, secrets.Vault(),
				svc, secrets, opts.Redactor, svc.TestConnection)
			if err != nil {
				return err
			}

			ctx, cancel := stopContext(c.Context())
			defer cancel()

			fmt.Fprintf(c.ErrOrStderr(), "qconnect: open %s to couple this browser (valid once, expires soon)\n", server.URL())
			if checkInteractive() {
				if required, err := server.AdminPassphraseRequired(); err == nil && required {
					fmt.Fprintln(c.ErrOrStderr(),
						"qconnect: press enter here to approve the coupled browser with the vault passphrase")
				}
			}
			removeLaunchFile, err := launchBrowser(ctx, server, opts.Opener)
			defer removeLaunchFile()
			if err != nil {
				fmt.Fprintln(c.ErrOrStderr(), "qconnect: could not open a browser automatically; use the URL above")
			}

			go runTerminalAdmin(ctx, c.InOrStdin(), c.ErrOrStderr(), server, secrets.Vault())

			return runWebServer(ctx, server, c.ErrOrStderr())
		},
	}
}

// runWebServer serves until ctx ends and names a recovery key and the result of a start over nobody confirmed.
func runWebServer(ctx context.Context, server *web.Server, stderr io.Writer) error {
	err := server.Run(ctx)
	if server.RecoveryKeyLost() {
		fmt.Fprintln(stderr, "qconnect: the recovery key of the vault was not confirmed; if you did not write it down, "+
			"run 'qconnect vault recovery-key create' for a new one")
	}
	if folders, copies, unread := server.StartedOverUnread(); unread {
		fmt.Fprintf(stderr, "qconnect: the vault was replaced by an empty one, but the page about it was not confirmed; the old "+
			"vault is still encrypted in %s\n", strings.Join(folders, ", "))
		if len(copies) > 0 {
			fmt.Fprintf(stderr, "qconnect: %s\n", plainCopiesWarning+strings.Join(copies, ", "))
		}
		fmt.Fprintln(stderr, noRecoveryKeyNote)
	}
	return err
}

// webSecrets returns the resolver 'qconnect web' reads its vault through. Like tuiSecrets (see
// internal/cli/tui.go) it never lets the resolver's own cascade ask this terminal for a passphrase on its
// own: this run's admin session, not an implicit prompt buried in credential resolution, is the one place
// a vault passphrase is ever asked for here, on the coupled browser's own masked form or explicitly on this
// terminal (see runTerminalAdmin).
func webSecrets(opts *Options) (*secret.Resolver, error) {
	secrets, err := opts.resolver()
	if err != nil {
		return nil, err
	}
	if v := secrets.Vault(); v != nil {
		secrets.WithVault(v, nil)
	}
	return secrets, nil
}

// runTerminalAdmin lets a person at this process's own terminal grant the coupled browser's admin
// approval, alongside its masked form: each time stdin delivers a line (pressing enter is enough; its
// content is discarded), it reads the vault passphrase covertly, the same hidden way every other management
// command does, through readVaultPassphrase, and grants it to the currently coupled session through
// server.VerifyAndGrantAdmin, the very check the browser's own form uses. It never runs at all without an
// interactive terminal, so a piped or headless run never blocks waiting for a line nobody sends, and it
// never accepts the passphrase as a command line argument, an environment variable, or a file. It returns
// once stdin reaches its end; ctx cancellation alone does not interrupt an in-flight read, since the
// process is exiting either way once the server itself stops.
func runTerminalAdmin(ctx context.Context, stdin io.Reader, stderr io.Writer, server *web.Server, v *vault.Vault) {
	if !checkInteractive() {
		return
	}
	scanner := bufio.NewScanner(stdin)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return
		}
		if !server.SessionCoupled() {
			fmt.Fprintln(stderr, "qconnect: no browser is coupled yet; open the URL above first")
			continue
		}
		if required, err := server.AdminPassphraseRequired(); err == nil && !required {
			fmt.Fprintln(stderr, "qconnect: this vault has no passphrase; the coupled browser needs no approval")
			continue
		}
		passphrase, err := readVaultPassphrase("vault passphrase: ")
		if err != nil {
			fmt.Fprintln(stderr, "qconnect: could not read the passphrase on this terminal")
			continue
		}
		if err := server.VerifyAndGrantAdmin(passphrase); err != nil {
			if errors.Is(err, vault.ErrWrongPassphrase) {
				fmt.Fprintln(stderr, "qconnect: wrong passphrase"+forgottenPassphraseHint(v))
			} else {
				fmt.Fprintln(stderr, "qconnect: admin approval refused")
			}
			continue
		}
		fmt.Fprintln(stderr, "qconnect: admin approval granted to the coupled browser")
	}
}

// buildOverview reads the providers and services of the overview a coupled browser is shown, from the
// configuration and the registry's provider metadata alone. It never resolves a secret.
func buildOverview(registry *capability.Registry, cfg *config.Config) web.Overview {
	core := application.New(registry, cfg, nil, nil)
	providers := core.Providers().Providers

	overview := web.Overview{
		Providers: make([]web.ProviderRow, 0, len(providers)),
		Services:  make([]web.ServiceRow, 0, len(cfg.Services)),
	}
	for _, p := range providers {
		overview.Providers = append(overview.Providers, web.ProviderRow{
			Provider: p.Provider, Description: p.Description, Note: p.Note,
			Tools: p.Tools, Connections: p.Connections, Configured: p.Configured,
		})
	}
	for _, name := range sortedKeys(cfg.Services) {
		service := cfg.Services[name]
		overview.Services = append(overview.Services, web.ServiceRow{
			Name: name, Provider: service.Provider, BaseURL: web.WithFaults(cfg, config.SectionServices, name,
				strings.Join(web.ServiceWhere(cfg, service), ", ")),
		})
	}
	return overview
}

// sortedKeys returns the keys of m in stable, ascending order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Package cli defines the command surface of the qconnect binary. Commands stay thin adapters: they parse
// global options, hand typed results to the encoders, and translate errors into exit codes.
package cli

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/envvar"
	"github.com/castrowithcee/qatlas-connect/internal/helptopics"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/selfupdate"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// version is overridden at build time with
// -ldflags "-X github.com/castrowithcee/qatlas-connect/internal/cli.version=<v>".
var version = "dev"

// Exit codes are part of the public contract.
const (
	exitOK      = 0
	exitRuntime = 1
	exitUsage   = 2
)

// Options carries the global flags to the application core.
type Options struct {
	Config     string
	Connection string
	Agent      bool
	Input      io.Reader
	Updater    *selfupdate.Client
	// Opener starts a browser on the given local file for 'qconnect web'. A test injects a fake so no run
	// of the test suite ever spawns a real browser; nil selects the platform default.
	Opener func(string) error

	// Format is resolved from Output and Agent before a command runs.
	Format output.Format
	// Redactor removes secret values from anything the process prints.
	Redactor *redact.Redactor
	// Secrets resolves credentials through the cascade. It is built on first use, from the directory the
	// configuration was resolved from; a test sets it beforehand so no run touches the credential store
	// of the machine it runs on.
	Secrets *secret.Resolver

	// unattended marks a run that serves requests nobody watches, so the resolver never waits for an
	// unlock prompt.
	unattended bool
	// interrupt replaces the signal handling of the commands that cancel their work; a test feeds its own
	// context through it instead of sending a signal. Nil selects the system signals.
	interrupt func(context.Context) (context.Context, context.CancelFunc)

	// program is the command tree with the shared conventions; the commands register their gates and
	// field selections through it, and run executes it.
	program *cobracli.Program
	// notice is written to stderr once before the command runs, see legacyNotice.
	notice string
	// errOut is where the audit event of a failed run goes, after its diagnostic; run sets it.
	errOut io.Writer
	// audit is the audit event of the mutation the failed command completed, if any.
	audit []byte
}

// resolver returns the credential resolver of this run, building it once.
func (o *Options) resolver() (*secret.Resolver, error) {
	if o.Secrets != nil {
		return o.Secrets, nil
	}
	path, err := config.Path(o.Config)
	if err != nil {
		return nil, err
	}
	// The plaintext file of earlier versions lives beside the configuration, so it follows the same
	// resolution: an explicit --config, QCONNECT_CONFIG, QCONNECT_HOME, or the default directory.
	resolver, err := secret.New(filepath.Dir(path), o.Redactor)
	if err != nil {
		// An unusable store selector is a mistake in the invocation, not a runtime failure.
		return nil, &UsageError{err}
	}
	if abs, err := filepath.Abs(path); err == nil {
		resolver.OpenWithMachineKey(abs)
	}
	if o.unattended {
		resolver.Unattended()
	}
	// The refresh tokens a run writes itself are logged in the vault's invocation log, signed where it can be.
	resolver.LogWrites(invokeLogWriter{logger: invokelog.New(resolver.Vault().Dir(), 0).WithClock(invokeLogClock), vault: resolver.Vault()})
	o.Secrets = resolver
	return o.Secrets, nil
}

// UsageError marks a usage or validation problem, which maps to exit code 2. Every other error is a
// runtime error and maps to exit code 1.
type UsageError struct{ Err error }

func (e *UsageError) Error() string { return e.Err.Error() }

func (e *UsageError) Unwrap() error { return e.Err }

// syntaxError is a usage error in the shape of the command line itself: an unknown command or flag, a flag
// that does not parse, or the wrong number of positional arguments. Only such an error is followed by the
// usage block; a request that is well formed but refused names its problem and its next step instead.
type syntaxError struct{ usage *UsageError }

func (e *syntaxError) Error() string { return e.usage.Error() }

func (e *syntaxError) Unwrap() error { return e.usage }

// newSyntaxError marks err as a syntax error, which keeps exit code 2 and adds the usage block.
func newSyntaxError(err error) error { return &syntaxError{&UsageError{err}} }

// registryForRun builds the registry a Run uses. It is a variable only so the test binary can hand every
// Run the one registry it already built instead of registering every provider again.
var registryForRun = defaultRegistry

// Run executes the root command against the given streams and returns the process exit code. It never
// terminates the process, so callers and tests share the same path.
func Run(args []string, stdout, stderr io.Writer) int {
	// The selftest and the transition step never touch the installation, the leftovers of an update beside the
	// program included: the kit still holds the previous program there until the step ended.
	if len(args) == 0 || (args[0] != "selftest" && args[0] != selfupdate.TransitionCommand) {
		selfupdate.CleanupLeftovers()
	}
	opts := &Options{Redactor: &redact.Redactor{}, Input: os.Stdin}
	// The standard library and other packages write their diagnostics through the standard logger, for
	// example the HTTP/2 transport under GODEBUG=http2debug, which prints every request header. Routing it
	// through the redactor of this run keeps a credential out of stderr even there.
	log.SetOutput(opts.Redactor.Writer(stderr))
	// Fallbacks to the former QATLAS_ variable names warn on stderr, never on stdout.
	defer envvar.SetWarnWriter(opts.Redactor.Writer(stderr))()
	reg := registryForRun()
	opts.notice = legacyNotice(os.Args[0], args, reg)
	root := newRootCommand(opts, reg)
	return run(root, opts, args, stdout, stderr)
}

// run executes the command tree of root, which newRootCommand built for opts, and returns the exit code.
// The diagnostic of a failure, the usage block of a syntax error, the exit code and the notice before the
// command belong to the kit's Execute; the audit event of a completed mutation follows the diagnostic.
func run(root *cobra.Command, opts *Options, args []string, stdout, stderr io.Writer) int {
	opts.errOut = stderr
	// The tree is complete here, also where a test replaced the function of a command.
	adaptErrors(root, opts)
	if opts.Input != nil {
		root.SetIn(opts.Input)
	}
	code := opts.program.Execute(args, stdout, stderr)
	removePlainCopies(root, opts, args, stderr)
	return code
}

func newRootCommand(opts *Options, reg *capability.Registry) *cobra.Command {
	if opts.Redactor == nil {
		opts.Redactor = &redact.Redactor{}
	}

	cmd := &cobra.Command{
		Use:   "qconnect",
		Short: "Command-line client for self-hosted knowledge and service backends",
		Long: "Qatlas Connect is a single command-line entry point to the knowledge and service backends you\n" +
			"already run. People configure named connections; agents discover and invoke tools through them.\n\n" +
			"Start here:\n" +
			"  qconnect agents   an agent: how to discover, describe, and invoke tools\n" +
			"  qconnect          a person: at a terminal, the editor to set up connections and what each one\n" +
			"                  may do ('qconnect tui' opens it too)\n\n" +
			"An agent discovers in small steps: 'qconnect providers' lists every provider with its tools and\n" +
			"connections, 'qconnect connections <provider>' the configured routes and what each one may do,\n" +
			"'qconnect tools <provider>' the tools they offer, 'qconnect describe <tool-id>' one complete\n" +
			"contract, and 'qconnect invoke <tool-id>' runs it. Discovery writes " + toonContract + ";\n" +
			"--output json is the interoperable alternative. 'qconnect mcp' serves the same steps as fixed\n" +
			"MCP tools over stdio and hands the guide of 'qconnect agents' to its client.",
		PersistentPreRunE: func(c *cobra.Command, _ []string) error {
			// The kit resolved --output and --agent before this hook runs; the commands read them from opts.
			opts.Agent, opts.Format = opts.program.Agent(), opts.program.Format()
			adoptProgramName(c)
			migrateConfig(c, opts, reg)
			return nil
		},
		// Without a subcommand a person at a terminal gets the editor; everyone else, and --agent always,
		// gets the overview.
		RunE: func(c *cobra.Command, _ []string) error {
			if opts.Agent || !checkTerminal() {
				return c.Help()
			}
			return startTUI(opts, reg, version)
		},
	}

	prog, err := cobracli.New(cmd, cobracli.Options{
		Version: version, Topics: helptopics.All(), Redactor: opts.Redactor,
		OutputHelp: "output format: table (default), json, compact, or toon; providers, connections, tools, and describe " +
			"write toon (default) or json; invoke writes json",
		AgentHelp: "agent mode: default output compact, next steps for agents, no progress display, update needs --yes --confirm, " +
			"tui is refused",
		Notice: opts.notice,
		Diagnosed: func(cobracli.Diagnosis) {
			writeAudit(opts.errOut, opts.audit, opts.Redactor)
		},
	})
	if err != nil {
		// The tree breaks a convention of the kit: a defect of this program, caught by TestCommandTreeFollowsKit.
		panic("qconnect: command tree: " + err.Error())
	}
	opts.program = prog

	f := cmd.PersistentFlags()
	f.StringVar(&opts.Config, "config", "", "path to the configuration file")
	f.StringVar(&opts.Connection, "connection", "", "name, id, or name|id of the connection to use (the id decides; 'qconnect connections' shows it); left out, the default or the one connection that offers the tool is used")

	cmd.AddCommand(
		newConfigCommand(opts, reg),
		newCredentialCommand(opts, reg),
		newVaultCommand(opts, reg),
		newProvidersCommand(opts, reg),
		newConnectionsCommand(opts, reg),
		newToolsCommand(opts, reg),
		newDescribeCommand(opts, reg, "describe", false),
		newDescribeCommand(opts, reg, "tool", true),
		newInvokeCommand(opts, reg),
		newRequestCommand(opts, reg),
		newWaitCommand(opts, reg),
		newRequestsCommand(opts, reg),
		newMCPCommand(opts, reg),
		newTUICommand(opts, reg, version),
		newWebCommand(opts, reg),
		newUpdateCommand(opts, reg, version),
		newSelftestCommand(opts), newTransitionCommand(),
	)
	return cmd
}

// DocumentationCommand returns the real command tree for release-time documentation generation. It is
// internal to this module, so the shipped CLI keeps one command definition without exposing a public Go API.
func DocumentationCommand(buildVersion string) *cobra.Command {
	opts := &Options{Redactor: &redact.Redactor{}, Input: os.Stdin}
	cmd := newRootCommand(opts, defaultRegistry())
	cmd.Version = buildVersion
	cmd.DisableAutoGenTag = true
	return cmd
}

// emit redacts and encodes a result to stdout. Only payload data reaches stdout. A command that offers a
// field selection projects before it emits; nothing here shortens a result, so a report never drops rows
// the caller believes it saw.
func emit(c *cobra.Command, opts *Options, result output.Result) error {
	return output.Encode(c.OutOrStdout(), opts.Format, redactResult(opts.Redactor, result))
}

// redactResult removes known secrets from string values before an encoder escapes or serializes them.
// Non-string values keep their types, and the input result stays unchanged.
func redactResult(redactor *redact.Redactor, result output.Result) output.Result {
	if redactor == nil {
		return result
	}

	switch r := result.(type) {
	case output.Collection:
		rows := make([]output.Row, len(r.Rows))
		for i, row := range r.Rows {
			rows[i] = make(output.Row, len(row))
			for name, value := range row {
				if text, ok := value.(string); ok {
					value = redactor.Apply(text)
				}
				rows[i][name] = value
			}
		}
		return output.Collection{Columns: r.Columns, Rows: rows}
	case output.Object:
		fields := make([]output.Field, len(r.Fields))
		for i, field := range r.Fields {
			fields[i] = field
			if text, ok := field.Value.(string); ok {
				fields[i].Value = redactor.Apply(text)
			}
		}
		return output.Object{Fields: fields}
	default:
		return result
	}
}

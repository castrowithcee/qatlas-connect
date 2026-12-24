package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
)

// toonContract names the format version of the discovery output. TOON 4.1 is a working draft, so the
// public contract names the exact target version instead of migrating silently with the specification.
const toonContract = "TOON 4.1 (https://github.com/toon-format/spec/blob/v4.1.1/SPEC.md)"

// newProvidersCommand lists the namespaces of the tool catalog. Discovery cascades: this command answers
// which namespaces exist, "connections" which routes a person configured, "tools <namespace>" which tools
// those routes offer, and "describe <id>" the contract of one tool. Each step stays small enough to read,
// however many providers are compiled in.
func newProvidersCommand(opts *Options, registry *capability.Registry) *cobra.Command {
	return &cobra.Command{
		Use:   "providers",
		Short: "List the tool namespaces this installation offers",
		Long: "Providers lists every namespace of the tool catalog, one row each: the provider, a one-line\n" +
			"description of the system, the note the configuration keeps on what that provider stands for\n" +
			"here (provider_notes, empty where there is none), the number of tools it offers, the number of\n" +
			"connections that can run them, and the number of connections configured for it at all.\n\n" +
			"connections counts a connection when it offers at least one tool of the provider, so one whose\n" +
			"effects offer none of its tools, or whose tools list is empty ('tools: []'), is left out of\n" +
			"it while configured still counts it, and 'qconnect connections' still lists it. 'qconnect config\n" +
			"validate' warns about such a connection. A provider without any connection stays listed with\n" +
			"zero. It is answered from the local configuration alone: no provider is contacted, no secret is\n" +
			"read, and no URL or credential is published.\n\n" +
			"The connections themselves, with what each one may do, are one 'qconnect connections' away, and\n" +
			"the tools of one namespace one 'qconnect tools <provider>' away.\n\n" +
			"The output is " + toonContract + " with LF line endings. --output json returns the same data as\n" +
			"JSON.",
		Args: noArgs,
		RunE: func(c *cobra.Command, args []string) error {
			format, err := discoveryFormat(c, opts)
			if err != nil {
				return err
			}
			core, err := applicationCore(opts, registry, false)
			if err != nil {
				return err
			}
			return emitDocument(c, format, core.Providers())
		},
	}
}

// newConnectionsCommand lists the configured routes. An agent learns here which connections exist, what
// each one is for, and what it may do, without ever seeing where a route leads or what it authenticates
// with.
func newConnectionsCommand(opts *Options, registry *capability.Registry) *cobra.Command {
	return &cobra.Command{
		Use:   "connections [provider]",
		Short: "List the configured connections and what each one may do",
		Long: "Connections lists every configured connection, or those of one provider, sorted by provider\n" +
			"and name. Each one is published with its name and its id, which --connection takes alone or\n" +
			"as name|id, its provider, the one-line description its owner maintains, which is empty where\n" +
			"there is none, the effects it offers, separated by spaces (with a tools list, the effects of the\n" +
			"listed tools), and how its tools list shapes what it offers:\n\n" +
			"  all-permitted  no tools list: every tool of its effects, except a tool whose contract says\n" +
			"                 requires_tool_allow_list\n" +
			"  listed         only the tools its tools list names, by ID or by prefix\n" +
			"  none           an empty tools list: no tool at all\n\n" +
			"temporary_tools adds tools until a time each: invoke one before its until, request it again after it.\n\n" +
			"A connection with a paths list is bound to projects: it is listed, and offered by every other\n" +
			"discovery and invoke command, only when the working directory, or the root of the Git repository\n" +
			"it lies in, is one of those directories or below one; a linked worktree also counts as its\n" +
			"repository's main working tree. Elsewhere it is left out as if it were not configured, and naming\n" +
			"it fails with unknown-connection. The paths are never published. 'qconnect help configuration'\n" +
			"explains them.\n\n" +
			"While the vault is encrypted and locked, a connection whose credential is of type vault cannot\n" +
			"be used, and every row gets a column unusable: vault-locked for such a connection, the code its\n" +
			"invoke would end with, and empty for the others. Locked means that no vault process holds the\n" +
			"vault unlocked; 'qconnect vault unlock' starts one. A vault an earlier version left without a\n" +
			"passphrase gives the same code; 'qconnect vault encrypt' sets one. The vault hands its secrets only\n" +
			"to a connection a person approved as it is configured now; one that was never approved or changed\n" +
			"since gets unusable: approval-required. Without such a connection the column is left out.\n\n" +
			"A connection a person switched off, or whose active_until has passed, gets state: disabled, a column\n" +
			"of its own that is left out while none is; active_until, the instant of the limit, is shown for\n" +
			"every connection that has one. It keeps its selection and offers no tool; naming it fails with\n" +
			"unsupported-capability and the reason connection-disabled. A faulty one gets state: invalid.\n\n" +
			"It is answered from the local configuration and the vault's state alone: no provider is\n" +
			"contacted, no secret is read, and no passphrase is asked for. No URL, credential, target, or\n" +
			"secret source is published. The tools one connection offers are one 'qconnect tools <provider>\n" +
			"--connection <name>' away.\n\n" +
			"The output is " + toonContract + " with LF line endings. --output json returns the same data as\n" +
			"JSON.",
		Args: atMostOneArg("provider"),
		RunE: func(c *cobra.Command, args []string) error {
			format, err := discoveryFormat(c, opts)
			if err != nil {
				return err
			}
			var provider string
			if len(args) == 1 {
				if _, ok := registry.ProviderMetadata(args[0]); !ok {
					return &UsageError{fmt.Errorf("unknown provider %q%s; run 'qconnect providers' to list the "+
						"providers", args[0], application.UnknownProviderHint(registry, args[0]))}
				}
				provider = args[0]
			}
			core, err := applicationCore(opts, registry, false)
			if err != nil {
				return err
			}
			core.SetForwardCheck(forwardAccessCheck(c.Context(), opts.resolver))
			return emitDocument(c, format, core.Connections(provider, vaultAccessCheck(c.Context(), opts)))
		},
	}
}

// newToolsCommand lists the tools of one namespace. A tool is one provider-qualified operation; the
// provider prefix is its namespace, not a command tree of its own, so the number of commands never grows
// with the catalog.
func newToolsCommand(opts *Options, registry *capability.Registry) *cobra.Command {
	var (
		query string
		all   bool
	)
	cmd := &cobra.Command{
		Use:   "tools <namespace> [group]",
		Short: "List the tools the configured connections offer",
		Long: "Tools lists the tools of one namespace that a configured connection offers, each with its ID,\n" +
			"its title, whether it reads or changes the remote system, the arguments it requires, and\n" +
			"whether it needs confirmation. It is answered from the local configuration alone: no provider\n" +
			"is contacted and no secret is read.\n\n" +
			"The namespace is the provider prefix of the tool IDs; 'qconnect providers' lists them. An entry\n" +
			"carries what an ordinary call needs: requires, the required arguments as name:form separated\n" +
			"by semicolons; confirm, true for a tool that needs --confirm; and target, the optional\n" +
			"argument that picks the target, as name:form, only where an offering connection does not bind\n" +
			"exactly one target. Other optional arguments stay with 'qconnect describe'. connections names\n" +
			"once, at the top, every connection that offers one of the listed tools; an entry has its own\n" +
			"connections, separated by spaces, only where fewer of them offer it. A column no entry uses\n" +
			"is left out.\n\n" +
			"--query searches without a namespace, or within the namespace and group: every term must occur\n" +
			"in the ID, title, description, or tags, in the text of the provider, or in the description of\n" +
			"a connection that offers the tool, best matches first. A provider with more than 50 tools\n" +
			"left after the filters answers with its groups; 'qconnect tools <namespace> <group>' lists\n" +
			"one group, and --query searches every group.\n\n" +
			"--connection keeps only the tools that connection offers. Run 'qconnect connections' to see which\n" +
			"tools are offered only until a time. --all lists the tools no connection offers as well, each with\n" +
			"a reason, one of\n\n" +
			"  effect-not-permitted      the connection's effects do not include the tool's effect\n" +
			"  requires-tool-allow-list  the tool needs a tools list that names it\n" +
			"  not-in-tools-list         the tools list neither names the tool nor covers it by a prefix\n" +
			"  no-local-files            the connection releases no directory for the tool's local files\n" +
			"  outside-targets           the connection's targets do not reach the tool\n" +
			"  connection-targets-outdated\n" +
			"                            the targets keep a former meaning; a person chooses them again\n" +
			"  connection-invalid        the connection is faulty; a person corrects it\n" +
			"  connection-disabled       a person switched the connection off, or its active_until passed\n" +
			"  no-connection             the provider has no configured connection\n\n" +
			"The output is " + toonContract + " with LF line endings. --output json returns the same data as\n" +
			"JSON.",
		Args: atMostTwoArgs("tool namespace", "group"),
		RunE: func(c *cobra.Command, args []string) error {
			format, err := discoveryFormat(c, opts)
			if err != nil {
				return err
			}
			if len(args) == 2 && args[0] == "" {
				return newSyntaxError(errors.New("a group needs a tool namespace"))
			}
			// Without a namespace and without a query this would print the whole catalog, which is the
			// answer the cascade exists to avoid. Naming the first step is more useful than that list.
			if len(args) == 0 && query == "" {
				return newSyntaxError(errors.New(
					"tools needs a namespace or --query; run 'qconnect providers' to list the namespaces"))
			}
			request := application.SearchRequest{Query: query, Connection: opts.Connection, All: all}
			if len(args) == 2 {
				request.Group = args[1]
			}
			if len(args) >= 1 {
				if _, ok := registry.ProviderMetadata(args[0]); !ok {
					return &UsageError{fmt.Errorf("unknown tool namespace %q%s; run 'qconnect providers' to list "+
						"the namespaces", args[0], application.UnknownProviderHint(registry, args[0]))}
				}
				request.Provider = args[0]
			}
			core, err := applicationCore(opts, registry, false)
			if err != nil {
				return err
			}
			response, err := core.Tools(request)
			if err != nil {
				return classifyUserError(err)
			}
			if err := emitDocument(c, format, response); err != nil {
				return err
			}
			// An empty answer that only the configuration causes says so on stderr, so stdout stays the
			// payload and the caller still learns where the tools went.
			if len(response.Groups) > 0 {
				var total int
				for _, group := range response.Groups {
					total += group.Tools
				}
				fmt.Fprintf(c.ErrOrStderr(), "qconnect: %d tools in %d groups; 'qconnect tools %s <group>' lists one "+
					"group, --query searches all\n", total, len(response.Groups), request.Provider)
			}
			if response.Hint != "" {
				fmt.Fprintf(c.ErrOrStderr(), "qconnect: %s\n", response.Hint)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&query, "query", "", "keep only the tools matching every term of this text")
	cmd.Flags().BoolVar(&all, "all", false, "also list the tools no connection offers, with the reason")
	return cmd
}

// newDescribeCommand describes exactly one tool. The tool ID is the only argument: there is no second verb
// below it, because the tool itself is the leaf of the public taxonomy.
func newDescribeCommand(opts *Options, registry *capability.Registry) *cobra.Command {
	var full bool
	cmd := &cobra.Command{
		Use:   "describe <tool-id>",
		Short: "Describe one tool contract",
		Long: "Describe prints the compact contract of one tool: its ID, version, title, description, risk\n" +
			"metadata, its arguments and result fields as tables, secret-free examples, and the\n" +
			"connections that can run it, each with its invoke value and description. It is answered from\n" +
			"the local configuration alone: no provider is contacted and no secret is read.\n\n" +
			"The argument table has one row per argument: name, type, whether it is required, form, limits,\n" +
			"and description. The form lists the allowed values separated by |, or names the written form.\n" +
			"The limits name a range such as 1..100, with len, items, keys, or each. A member of an object\n" +
			"argument has a row of its own, such as address.city, and inside a list line_items[].name. The\n" +
			"field table names the result fields the same way. For some tools that return a list it explains\n" +
			"only the entry fields usually selected: selectable_fields names every one, untrusted_fields and\n" +
			"truncatable_fields mark the others, and --full describes all.\n\n" +
			"--full prints the complete descriptor instead, with the provider, the tags, and the input and\n" +
			"output schema as JSON Schema. With --connection a connection that does not offer the tool is\n" +
			"refused with unsupported-capability.\n\n" +
			"The output is " + toonContract + " with LF line endings. --output json returns the same data as\n" +
			"JSON.",
		Args: exactlyOneArg("tool ID"),
		RunE: func(c *cobra.Command, args []string) error {
			format, err := discoveryFormat(c, opts)
			if err != nil {
				return err
			}
			core, err := applicationCore(opts, registry, false)
			if err != nil {
				return err
			}
			core.SetForwardCheck(forwardAccessCheck(c.Context(), opts.resolver))
			response, err := core.Describe(application.DescribeRequest{
				Operation: args[0], Connection: opts.Connection,
			})
			if err != nil {
				return classifyUserError(err)
			}
			var tool any = response.Operation
			if !full {
				tool = application.Compact(response.Operation)
			}
			return emitDocument(c, format, struct {
				Tool        any                         `json:"tool"`
				Connections []application.ConnectionRef `json:"connections"`
			}{tool, response.Connections})
		},
	}
	cmd.Flags().BoolVar(&full, "full", false,
		"print the complete descriptor with the input and output schema instead of the compact contract")
	return cmd
}

// newInvokeCommand runs one tool. The tool ID is positional and only the schema-dependent arguments come
// from --arg or stdin, so an agent can never smuggle a route, a header, or a credential past the contract.
func newInvokeCommand(opts *Options, registry *capability.Registry) *cobra.Command {
	var full bool
	var flagArgs []string
	var fields *cobracli.Fields
	cmd := &cobra.Command{
		Use:   "invoke <tool-id>",
		Short: "Invoke one tool",
		Long: "Invoke runs the named tool through the application core, which validates the arguments against\n" +
			"the input schema before it selects a connection or contacts a provider.\n\n" +
			"The arguments come either from --arg name=value, repeated once per argument, or from stdin as\n" +
			"exactly one JSON object. With --arg, stdin is not read; otherwise it is read unless it is a\n" +
			"terminal. --arg takes its type from the input schema; write an argument that is a list or an\n" +
			"object as JSON, for example --arg 'labels=[\"bug\"]'.\n\n" +
			"--connection selects the route when the configuration leaves more than one, and --confirm\n" +
			"confirms this request of a tool that changes data.\n\n" +
			"--fields keeps only the named members in each entry of the tool's result list, comma separated\n" +
			"or repeated, or of the result itself where it has no list. The selectable names are the\n" +
			"selectable_fields of 'qconnect describe'; an unknown name is invalid-request. --full returns\n" +
			"the whole result instead of the default fields of a tool.\n\n" +
			"Every invoke ends within 60 seconds. The result is written to stdout as JSON, the only format\n" +
			"invoke writes. Diagnostics and the audit event of a confirmed mutation go to stderr.\n\n" +
			"An interrupt (Ctrl+C, SIGTERM) cancels the call, writes its log entry and audit event, and ends\n" +
			"the command with exit code 7; a second one ends it at once. A change that was cancelled may have\n" +
			"been applied: read the current state before you repeat it.",
		Args: exactlyOneArg("tool ID"),
		RunE: func(c *cobra.Command, args []string) error {
			if err := checkInvokeFormat(c, opts); err != nil {
				return err
			}
			// --confirm is the kit's flag; the contract of the tool decides whether a request needs it.
			confirm, _ := c.Flags().GetBool("confirm")
			return invokeOnce(c, opts, registry, args[0], invokeFlags{
				args: flagArgs, confirm: confirm, fields: fields.Names(), full: full,
			})
		},
	}
	// A tool's contract, not the command, says whether a request changes data, so the application core checks
	// --confirm against it; the flag itself is the kit's.
	opts.program.AddGate(cmd, cobracli.Gates{Change: true})
	fields = opts.program.AddFields(cmd)
	cmd.Flags().BoolVar(&full, "full", false,
		"return the whole result instead of the default fields that describe lists")
	cmd.Flags().StringArrayVar(&flagArgs, "arg", nil,
		"one tool argument as name=value, repeated per argument; typed by the input schema")
	return cmd
}

// invokeArguments takes the arguments from whichever way the caller used. --arg wins without looking at
// stdin, and a terminal on stdin is never read: either would otherwise wait for an end of input that an
// agent's open pipe or a person's shell never sends. Reading stdin ends with ctx at the latest.
func invokeArguments(ctx context.Context, c *cobra.Command, registry *capability.Registry, id string,
	flagArgs []string) (json.RawMessage, error) {
	if len(flagArgs) > 0 {
		// An unknown tool has no schema to type against. The values stay strings and the core reports the
		// unknown tool, which is the error the caller actually made.
		descriptor, _, _ := registry.Lookup(id)
		arguments, err := argumentsFromFlags(descriptor.InputSchema, flagArgs)
		if err != nil {
			return nil, &UsageError{err}
		}
		return arguments, nil
	}
	input := c.InOrStdin()
	if terminal(input) {
		return json.RawMessage(`{}`), nil
	}

	type outcome struct {
		arguments json.RawMessage
		err       error
	}
	done := make(chan outcome, 1)
	go func() {
		arguments, err := readInvokeArguments(input)
		done <- outcome{arguments, err}
	}()
	select {
	case got := <-done:
		if got.err != nil {
			return nil, &UsageError{got.err}
		}
		return got.arguments, nil
	case <-ctx.Done():
		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, ctx.Err()
		}
		return nil, &deadlineError{err: fmt.Errorf("stdin did not end within %s; close it after the JSON "+
			"arguments object, or pass the arguments with --arg", seconds(invokeTimeout))}
	}
}

// terminal reports whether the input is an interactive terminal. Anything that is not a file, such as the
// reader of a test or an embedding program, counts as a pipe and is read.
func terminal(input io.Reader) bool {
	file, ok := input.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// discoveryFormat resolves the output format of the discovery commands. TOON is the default because these
// commands exist for agents; an explicit --output json is the interoperable alternative. The scalar formats
// cannot render nested discovery data, so asking for one is a usage error rather than a partial answer.
func discoveryFormat(c *cobra.Command, opts *Options) (output.Format, error) {
	if !c.Flags().Changed("output") {
		return output.FormatTOON, nil
	}
	switch opts.Format {
	case output.FormatTOON, output.FormatJSON:
		return opts.Format, nil
	}
	return "", &UsageError{fmt.Errorf("'%s' writes %s or %s, not %s; omit --output for %s or pass --output %s",
		c.CommandPath(), output.FormatTOON, output.FormatJSON, opts.Format, output.FormatTOON, output.FormatJSON)}
}

// checkInvokeFormat refuses an output format invoke does not write. A tool result is nested JSON of any
// shape, which the scalar formats cannot render, so invoke writes JSON only. --agent alone stays valid: it
// asks for machine-readable output, which the JSON result already is.
func checkInvokeFormat(c *cobra.Command, opts *Options) error {
	if !c.Flags().Changed("output") || opts.Format == output.FormatJSON {
		return nil
	}
	return &UsageError{fmt.Errorf("'%s' writes its result as %s, not %s; omit --output or pass --output %s",
		c.CommandPath(), output.FormatJSON, opts.Format, output.FormatJSON)}
}

// tablePayload is implemented by a payload whose TOON rendering needs a different encoding than its JSON:
// entries with empty fields left out cannot form a TOON table, so it returns the same data with entries of
// one common field set.
type tablePayload interface{ TOONPayload() any }

// emitDocument writes one discovery document. Both formats render the JSON encoding of payload, TOON from
// its tablePayload view where it has one, so the TOON default and --output json carry the same data: TOON
// is a rendering of the JSON data model here, not a second contract. Members keep the order of the
// encoding, which is the declaration order of the Go structs and the written order of a raw schema, so both
// formats name an entry before they describe it.
func emitDocument(c *cobra.Command, format output.Format, payload any) error {
	if format == output.FormatJSON {
		encoded, err := application.EncodeJSON(payload)
		if err != nil {
			return fmt.Errorf("encode discovery document: %w", err)
		}
		_, err = c.OutOrStdout().Write(append(encoded, '\n'))
		return err
	}
	if table, ok := payload.(tablePayload); ok {
		payload = table.TOONPayload()
	}
	encoded, err := application.EncodeJSON(payload)
	if err != nil {
		return fmt.Errorf("encode discovery document: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	document, err := orderedValue(decoder)
	if err != nil {
		return fmt.Errorf("encode discovery document: %w", err)
	}
	toon, err := output.MarshalTOON(document)
	if err != nil {
		return fmt.Errorf("encode discovery document: %w", err)
	}
	_, err = c.OutOrStdout().Write(append(toon, '\n'))
	return err
}

// orderedValue decodes the next JSON value like encoding/json into any, except that an object becomes an
// output.Object, which keeps its members in the order they were written rather than sorting them.
func orderedValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		object := output.Object{Fields: []output.Field{}}
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			value, err := orderedValue(decoder)
			if err != nil {
				return nil, err
			}
			object.Fields = append(object.Fields, output.Field{Name: key.(string), Value: value})
		}
		_, err = decoder.Token()
		return object, err
	case json.Delim('['):
		array := []any{}
		for decoder.More() {
			value, err := orderedValue(decoder)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		_, err = decoder.Token()
		return array, err
	}
	return token, nil
}

func exactlyOneArg(what string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) != 1 {
			return newSyntaxError(fmt.Errorf("expected exactly one %s, got %d", what, len(args)))
		}
		return nil
	}
}

func atMostTwoArgs(first, second string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) > 2 {
			return newSyntaxError(fmt.Errorf("expected at most one %s and one %s, got %d arguments", first,
				second, len(args)))
		}
		return nil
	}
}

func atMostOneArg(what string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) > 1 {
			return newSyntaxError(fmt.Errorf("expected at most one %s, got %d", what, len(args)))
		}
		return nil
	}
}

package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/accessrequest"
	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// newRequestCommand asks for tools a connection does not offer. A request changes nothing, so the command
// has no confirmation gate, needs no terminal, no passphrase, and no agent token.
func newRequestCommand(opts *Options, registry *capability.Registry) *cobra.Command {
	var (
		reason   string
		remove   bool
		create   bool
		provider string
		name     string
		targets  []string
	)
	cmd := &cobra.Command{
		Use:   "request [--remove | --create-connection --provider <id> --name <name> [--target <target>]...] <tool-id or prefix>...",
		Short: "Ask the user for tools a connection does not offer",
		Long: "Request asks for tools that a connection of this project does not offer, so that the user can offer\n" +
			"them. Name each tool by its ID, or a group by a prefix <provider>.<segment>.*; 'qconnect tools\n" +
			"<provider> --all' names, as requestable_on, the connection to ask. Ask only for what the task\n" +
			"needs. One call names the tools of one provider, at most 50, and is accepted or refused as a\n" +
			"whole.\n\n" +
			"--connection selects the connection like it does for invoke.\n\n" +
			"--reason gives the user a short reason, shown as untrusted text and never logged.\n\n" +
			"--remove asks that the connection stop offering tools it offers now. Name tools or prefixes the\n" +
			"connection offers. The user can only accept or decline it; request-blocked never answers it.\n\n" +
			"--create-connection asks the user to set up a new connection when no connection of a provider\n" +
			"fits. Give --provider, --name (the name you wish), each --target the connection should reach\n" +
			"(repeatable), and the tools or prefixes it should offer, at most 50. It takes no --connection\n" +
			"and no credential, service, URL, or secret: the user chooses those in 'qconnect tui'.\n\n" +
			"A request changes nothing by itself. It stays open for 14 days, and a further request for the\n" +
			"same connection joins it. Stop then, tell the user what you asked for, and look at 'qconnect\n" +
			"tools' later to see whether the tool is offered. Asking again does not hasten the decision. A tool the user blocked ends with\n" +
			"request-blocked: do not request it again.\n\n" +
			"The output is " + toonContract + " with LF line endings. --output json returns the same data as\n" +
			"JSON.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return newSyntaxError(fmt.Errorf("expected at least one tool ID or prefix"))
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			format, err := discoveryFormat(c, opts)
			if err != nil {
				return err
			}
			core, err := applicationCoreForRequest(opts, registry, "cli")
			if err != nil {
				return err
			}
			var kind string
			switch {
			case remove && create:
				return newSyntaxError(fmt.Errorf("--remove and --create-connection exclude each other"))
			case remove:
				kind = string(accessrequest.KindRemoveTools)
			case create:
				kind = string(accessrequest.KindCreateConnection)
			}
			response, err := core.RequestTools(application.ToolRequest{
				Connection: opts.Connection, Tools: args, Reason: reason, Kind: kind,
				Provider: provider, Name: name, Targets: targets,
			})
			if err != nil {
				return classifyUserError(err)
			}
			return emitDocument(c, format, response)
		},
	}
	cmd.Flags().BoolVar(&remove, "remove", false, "ask that the connection stop offering the named tools instead of offering them")
	cmd.Flags().BoolVar(&create, "create-connection", false, "ask the user to set up a new connection instead of offering tools on an existing one")
	cmd.Flags().StringVar(&provider, "provider", "", "with --create-connection: the provider of the wished connection")
	cmd.Flags().StringVar(&name, "name", "", "with --create-connection: the wished name of the connection")
	cmd.Flags().StringArrayVar(&targets, "target", nil, "with --create-connection: a target the connection should reach, repeatable")
	cmd.Flags().StringVar(&reason, "reason", "", "a short reason for the user, shown as untrusted text and never logged")
	return cmd
}

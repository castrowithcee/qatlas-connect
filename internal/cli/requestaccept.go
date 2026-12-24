package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/accessrequest"
	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// acceptFlags are the flags of 'qconnect requests approve' that say how to accept. Unregistered they say nothing.
type acceptFlags struct {
	as, span string
	limited  func() bool
}

func (f *acceptFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.as, "as", "", "how to accept on a connection that offers its tools by effect: "+
		"effect adds the effects, tools switches the connection to a tools list")
	cmd.Flags().StringVar(&f.span, "for", "", "offer the tools for this long only, such as 45m, 2h30m or 3d, "+
		"without changing the effects or the tools list")
	f.limited = func() bool { return cmd.Flags().Changed("for") }
}

func (f *acceptFlags) parse() (manage.AcceptMode, time.Duration, error) {
	// An empty --for is a mistake: ignored, it would offer the tools without an end.
	if f.limited != nil && f.limited() {
		if f.as != "" {
			return "", 0, &UsageError{&application.InvalidRequestError{Message: "--for and --as exclude each other: --for " +
				"offers the tools for a limited time and changes neither the effects nor the tools list"}}
		}
		span, err := manage.ParseLimit(f.span)
		if err != nil {
			return "", 0, &UsageError{&application.InvalidRequestError{Message: "--for: " + err.Error()}}
		}
		return manage.AcceptTemporary, span, nil
	}
	switch f.as {
	case "":
		return "", 0, nil
	case "effect":
		return manage.AcceptAddEffects, 0, nil
	case "tools":
		return manage.AcceptSwitchToList, 0, nil
	}
	return "", 0, &UsageError{&application.InvalidRequestError{Message: fmt.Sprintf("--as takes effect or tools, not %q", f.as)}}
}

// acceptModeError refuses what the flags make impossible before the passphrase is asked: --as on a connection
// with a tools list, and neither flag on a connection by effect, which names the ways with their consequence from
// the preview.
func acceptModeError(preview manage.RequestPreview, mode manage.AcceptMode) error {
	message := ""
	switch {
	case len(preview.Entries) == 0:
	case preview.Kind == accessrequest.KindRemoveTools:
		message = removeModeMessage(preview, mode)
	case mode == manage.AcceptTemporary:
	case !preview.ByEffects && mode != "":
		message = listModeMessage(preview)
	case preview.ByEffects && mode == "":
		message = acceptChoiceMessage(preview)
	}
	if message == "" {
		return nil
	}
	return &UsageError{&application.InvalidRequestError{Message: message}}
}

func listModeMessage(p manage.RequestPreview) string {
	return fmt.Sprintf("connection %s offers a tools list, so --as does not apply; leave it out", p.Connection)
}

// removeModeMessage says what is wrong with mode for a request to remove tools, "" for nothing.
func removeModeMessage(p manage.RequestPreview, mode manage.AcceptMode) string {
	switch {
	case mode == manage.AcceptTemporary:
		return "a request to remove tools cannot be approved for a limited time, so --for does not apply; leave it out"
	case !p.ByEffects && mode != "":
		return listModeMessage(p)
	case !p.Switches && mode != "":
		return "these tools are offered for a limited time only, so --as does not apply; leave it out"
	case p.Switches && mode != manage.AcceptSwitchToList:
		return removeChoiceMessage(p)
	}
	return ""
}

func removeChoiceMessage(p manage.RequestPreview) string {
	return fmt.Sprintf("connection %s offers its tools by effect, so removing tools needs --as tools: it switches the "+
		"connection to a tools list of %d %s, and tools added later no longer join by themselves",
		p.Connection, p.Remaining, plural(p.Remaining, "tool", "tools"))
}

func acceptChoiceMessage(p manage.RequestPreview) string {
	var w strings.Builder
	fmt.Fprintf(&w, "connection %s offers its tools by effect; choose with --as how to accept: ", p.Connection)
	if len(p.AddEffectsBlockedBy) > 0 {
		fmt.Fprintf(&w, "--as effect is not possible, %s needs its exact ID in a tools list; ", p.AddEffectsBlockedBy[0])
	} else {
		var gains []string
		for _, gain := range p.AddEffects {
			gains = append(gains, fmt.Sprintf("%s (%d %s)", gain.Effect, gain.Tools, plural(gain.Tools, "tool", "tools")))
		}
		what := "adds no effect"
		if len(gains) > 0 {
			what = "adds " + strings.Join(gains, ", ")
		}
		fmt.Fprintf(&w, "--as effect %s, and tools of these effects added later are offered too; ", what)
	}
	fmt.Fprintf(&w, "--as tools switches the connection to a tools list of %d %s, and tools added later no longer join by themselves",
		p.SwitchTools, plural(p.SwitchTools, "tool", "tools"))
	w.WriteString("; or offer them for a limited time with --for, such as --for 30m, which changes neither")
	return w.String()
}

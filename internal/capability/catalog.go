package capability

import (
	"fmt"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// UnknownConnectionError reports a connection that is not configured. Suggestion is the configured name the
// unknown one most likely misspells, or empty.
type UnknownConnectionError struct {
	Name       string
	Suggestion string
	// Provider and Operation name what the request asked the connection for, where it named that; the
	// next step of the diagnostic points to the connections configured for them.
	Provider  string
	Operation string
	// MayBeBound is true when the configuration binds connections to project paths, so the name may belong
	// to a connection of another project. The message then says that much in general, and never which
	// connection or which path.
	MayBeBound bool
}

func (e *UnknownConnectionError) Error() string {
	message := fmt.Sprintf("unknown connection %q; a connection is named by its name or id", e.Name)
	if e.Suggestion != "" {
		message = fmt.Sprintf("unknown connection %q (did you mean %q?); a connection is named by its name or id",
			e.Name, e.Suggestion)
	}
	if e.MayBeBound {
		message += "; a connection can also be bound to the paths of other projects and is unknown outside them"
	}
	return message
}

// Advice is what a person's decision can do about a refusal, as the core decided it from the reason. At
// most one member is set. Request names the connection a tool request can ask on; Enable names the
// connection the user switches on, and Expired says its active_until has passed instead of the user having
// switched it off. Correct names the faulty connection the user corrects.
type Advice struct {
	Request string
	Enable  string
	Correct string
	Expired bool
}

// State words why a connection to enable is off, or "" when the advice names none.
func (a Advice) State() string {
	switch {
	case a.Enable == "":
		return ""
	case a.Expired:
		return "its active_until has passed"
	}
	return "the user switched it off"
}

// UnsupportedError reports that an operation is not offered. Connection is empty when no configured
// connection offers it at all. Reason is the refusal of the configuration rule when that rule decided, and
// empty when a provider refused the request for a reason of its own.
type UnsupportedError struct {
	Connection string
	Capability string
	Reason     config.Refusal
	Advice     Advice
}

func (e *UnsupportedError) Error() string {
	if e.Connection == "" {
		return fmt.Sprintf("no configured connection offers tool %q", e.Capability)
	}
	message := fmt.Sprintf("connection %q does not offer tool %q", e.Connection, e.Capability)
	if state := e.Advice.State(); state != "" {
		return message + fmt.Sprintf(" (%s: %s)", e.Reason, state)
	}
	if e.Reason != "" {
		message += fmt.Sprintf(" (%s)", e.Reason)
	}
	// The next step names discovery, which reads differently on the command line and over MCP, so the
	// surface that shows the message appends it.
	return message
}

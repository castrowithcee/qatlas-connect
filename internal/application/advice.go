package application

import (
	"fmt"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// notOfferedHint tells a discovery answer without any listed tool that matching tools exist which no
// connection offers, and how to list them. It is empty for an answer that lists tools, for one that
// already lists everything, and for one that matches no tool at all.
func (c *Core) notOfferedHint(request SearchRequest, listed int) string {
	if request.All || listed > 0 || request.Cursor != "" {
		return ""
	}
	request.All = true
	every, err := c.catalog(request, "", 0)
	if err != nil || len(every) == 0 {
		return ""
	}
	noun := "tools"
	if len(every) == 1 {
		noun = "tool"
	}
	return fmt.Sprintf("%d matching %s exist that no connection offers; search with all to list them "+
		"with the reason", len(every), noun)
}

// refusalAdvice decides what a person's decision can do about reason on connection: a switched-off or
// expired connection is switched on, and a reason that a decision of the user changes is asked for with a
// tool request on a connection that accepts it. Any other reason has no advice.
func (c *Core) refusalAdvice(connection string, d capability.Descriptor, reason config.Refusal) capability.Advice {
	switch reason {
	case config.RefusalDisabled:
		if connection == "" {
			connection = c.firstDisabled(d)
		}
		return capability.Advice{Enable: connection, Expired: c.config.Connections[connection].Expired(c.now())}
	case config.RefusalToolsList, config.RefusalToolAllowList, config.RefusalEffect:
		request := SearchRequest{Connection: connection}
		return capability.Advice{Request: c.requestableOn(request, d, c.requestEnv().Requestable())}
	}
	return capability.Advice{}
}

// firstDisabled is the first connection of the tool's provider, by name, that is off for the tool.
func (c *Core) firstDisabled(d capability.Descriptor) string {
	for _, name := range c.connectionNames(d.Provider) {
		if c.config.ConnectionRefusal(name, d.Tool(), c.now()) == config.RefusalDisabled {
			return name
		}
	}
	return ""
}

// unsupported is the refusal of one connection to offer the tool, with the next step for its reason.
func (c *Core) unsupported(connection string, d capability.Descriptor, reason config.Refusal) error {
	return &capability.UnsupportedError{Connection: connection, Capability: d.ID, Reason: reason,
		Advice: c.refusalAdvice(connection, d, reason)}
}

// selectionError is the refusal of a tool that no connection can be selected for, with the next step for
// the reason that comes closest to offering it.
func (c *Core) selectionError(d capability.Descriptor) error {
	return &ConnectionSelectionError{Operation: d.ID, Advice: c.refusalAdvice("", d, c.refusal(SearchRequest{}, d))}
}

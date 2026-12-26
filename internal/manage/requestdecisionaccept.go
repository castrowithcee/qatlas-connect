package manage

import (
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/accessrequest"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// accept returns the configuration after accepting in and enters into result how it was accepted. It writes
// nothing, and an error means that nothing may be changed.
func (d *decisionState) accept(in RequestDecision, result *RequestDecisionResult) (*config.Config, error) {
	switch byEffects := d.cfg.Connections[d.name].Tools == nil; {
	case in.Mode == AcceptTemporary || in.Span != 0:
		return d.acceptTemporary(in, result)
	case in.Mode != "" && !byEffects:
		return nil, decisionError(RequestCodeInvalid,
			"this connection offers a tools list, so accepting needs no choice between adding effects and a list")
	case d.req.Kind == accessrequest.KindRemoveTools:
		return d.acceptRemoval(in, result)
	case !byEffects:
		return d.planAccept().add, nil
	}
	plan := d.planAccept()
	result.Mode = in.Mode
	switch {
	case in.Mode == AcceptSwitchToList:
		return plan.list, nil
	case in.Mode == AcceptAddEffects && len(plan.addBlockedBy) > 0:
		return nil, decisionError(RequestCodeNeedsList,
			"%s needs its exact ID in a tools list; switch the connection to a tools list or accept it for a limited time",
			shortEntry(plan.addBlockedBy[0]))
	case in.Mode == AcceptAddEffects:
		return plan.add, nil
	}
	return nil, decisionError(RequestCodeInvalid,
		"this connection offers its tools by effect; choose to add the effects, to switch to a tools list, or to accept for a limited time")
}

func (d *decisionState) acceptRemoval(in RequestDecision, result *RequestDecisionResult) (*config.Config, error) {
	plan := d.planRemove()
	switch {
	case plan.switches && in.Mode != AcceptSwitchToList:
		return nil, decisionError(RequestCodeInvalid,
			"this connection offers its tools by effect; removing tools needs switching it to a tools list")
	case !plan.switches && in.Mode != "":
		return nil, decisionError(RequestCodeInvalid,
			"these tools are offered for a limited time only, so removing them needs no switch to a tools list")
	case !d.removalHolds(plan):
		return nil, decisionError(RequestCodeInvalid,
			"removing these tools would change what else the connection offers; nothing was changed")
	}
	result.Mode = in.Mode
	return plan.cfg, nil
}

// acceptTemporary offers the selected tools until the span of in has passed since the decision. The effects, the
// tools list and the blocked tools of the connection stay as they are.
func (d *decisionState) acceptTemporary(in RequestDecision, result *RequestDecisionResult) (*config.Config, error) {
	switch {
	case d.req.Kind == accessrequest.KindRemoveTools:
		return nil, decisionError(RequestCodeInvalid, "a request to remove tools cannot be accepted for a limited time")
	case in.Mode != AcceptTemporary:
		return nil, decisionError(RequestCodeInvalid,
			"a duration accepts for a limited time, which goes with neither adding effects nor a tools list")
	case in.Span <= 0:
		return nil, decisionError(RequestCodeInvalid, "accepting for a limited time needs a duration")
	}
	var edits []TemporaryEdit
	for _, entry := range d.selected {
		if !d.coveredBySelection(entry) {
			edits = append(edits, TemporaryEdit{Tool: entry, Span: in.Span})
		}
	}
	cfg := d.cfg.Clone()
	if err := EditTemporaryTools(cfg, d.name, d.env.Now, edits...); err != nil {
		return nil, decisionError(RequestCodeInvalid, "%s; nothing was changed", err)
	}
	result.Mode, result.Until = in.Mode, LimitEnd(d.env.Now, in.Span)
	return cfg, nil
}

// coveredBySelection reports whether a selected prefix covers the tool entry, so it needs no entry of its own.
func (d *decisionState) coveredBySelection(entry string) bool {
	return slices.ContainsFunc(d.ownTools(), func(tool config.ToolMetadata) bool {
		return tool.ID == entry && slices.ContainsFunc(d.selected, func(prefix string) bool {
			return config.ToolPrefixCovers(d.provider, prefix, tool)
		})
	})
}

// uncovered are the tools below a selected prefix that accepting leaves out, because only their exact ID can
// release them.
func (d *decisionState) uncovered() []string {
	var out []string
	for _, tool := range d.ownTools() {
		if !tool.RequiresToolAllowList || slices.Contains(d.selected, tool.ID) || d.offers(d.cfg, tool) {
			continue
		}
		if slices.ContainsFunc(d.selected, func(prefix string) bool {
			stem, ok := config.ToolPrefixStem(d.provider, prefix)
			return ok && strings.HasPrefix(tool.ID, stem)
		}) {
			out = append(out, tool.ID)
		}
	}
	return out
}

// endTemporary ends the temporary entries of cfg's connection that offer a removed tool. An entry of a prefix is
// replaced by the exact IDs of the other tools it alone offers, each until the same end, and is returned.
func (d *decisionState) endTemporary(cfg *config.Config, removed map[string]bool) []string {
	conn, permanent := cfg.Connections[d.name].WithoutExpiredTools(d.env.Now), d.permanent()
	var next, split []config.TemporaryTool
	for _, entry := range conn.TemporaryTools {
		switch {
		case removed[entry.Tool]:
		case slices.ContainsFunc(d.covered(entry.Tool), func(tool config.ToolMetadata) bool { return removed[tool.ID] }):
			split = append(split, entry)
		default:
			next = append(next, entry)
		}
	}
	var prefixes []string
	for _, entry := range split {
		prefixes = append(prefixes, entry.Tool)
		for _, tool := range d.covered(entry.Tool) {
			if !removed[tool.ID] && d.offers(d.cfg, tool) && !d.offers(permanent, tool) {
				next = keepLonger(next, config.TemporaryTool{Tool: tool.ID, Until: entry.Until})
			}
		}
	}
	conn.TemporaryTools = next
	cfg.Connections[d.name] = conn
	return prefixes
}

// keepLonger adds entry to entries, which hold at most one entry per tool: the later end stays.
func keepLonger(entries []config.TemporaryTool, entry config.TemporaryTool) []config.TemporaryTool {
	at := slices.IndexFunc(entries, func(e config.TemporaryTool) bool { return e.Tool == entry.Tool })
	if at < 0 {
		return append(entries, entry)
	}
	if end, err := config.ParseExpiryTime(entries[at].Until); err != nil || entry.Running(end) {
		entries[at].Until = entry.Until
	}
	return entries
}

// limitEnds are the instants at which what the connection of cfgs offers can change by itself: now and the end of
// every running temporary entry.
func (d *decisionState) limitEnds(cfgs ...*config.Config) []time.Time {
	out := []time.Time{d.env.Now}
	for _, cfg := range cfgs {
		for _, entry := range cfg.Connections[d.name].TemporaryTools {
			if end, err := config.ParseExpiryTime(entry.Until); err == nil && entry.Running(d.env.Now) {
				out = append(out, end)
			}
		}
	}
	return out
}

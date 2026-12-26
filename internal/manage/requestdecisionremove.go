package manage

import (
	"slices"
	"sort"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// removePlan is the change accepting a request to remove tools makes, computed once for the preview and
// the save.
type removePlan struct {
	// cfg is the configuration after accepting.
	cfg *config.Config
	// switches is true when cfg switches a connection by effect to a tools list, which it does unless every
	// removed tool was offered for a limited time only.
	switches bool
	// removed are the IDs of the tools the connection stops offering.
	removed []string
	// remaining is the number of tools the connection offers afterwards.
	remaining int
	// split are the prefix entries of the tools list and of the temporary tools that were replaced by the exact IDs
	// of their other tools.
	split []string
}

// planRemove computes the configuration without the selected tools. A connection with a tools list drops
// the exact entries of the selection; a prefix entry that covers a selected tool is replaced by the exact
// IDs of the tools it still covers and the connection offers today. A connection by effect becomes a tools
// list of every tool it offers except the selected ones, unless it offers those for a limited time only. Temporary
// entries that offer a selected tool end the same way (see endTemporary).
func (d *decisionState) planRemove() removePlan {
	var plan removePlan
	removed := map[string]bool{}
	for _, entry := range d.selected {
		for _, tool := range d.covered(entry) {
			if d.offers(d.cfg, tool) {
				removed[tool.ID] = true
			}
		}
	}
	for id := range removed {
		plan.removed = append(plan.removed, id)
	}
	sort.Strings(plan.removed)

	own, permanent := d.ownTools(), d.permanent()
	keepsToday := func(tool config.ToolMetadata) bool { return d.offers(permanent, tool) && !removed[tool.ID] }
	list := d.cfg.Connections[d.name].Tools
	plan.switches = list == nil && slices.ContainsFunc(own, func(tool config.ToolMetadata) bool {
		return removed[tool.ID] && d.offers(permanent, tool)
	})
	plan.cfg = d.withConnection(func(c *config.Connection) {
		switch {
		case list != nil:
			c.Tools, plan.split = d.splitList(list, removed, keepsToday)
		case plan.switches:
			c.Effects = nil
			c.Tools = []string{}
			for _, tool := range own {
				if keepsToday(tool) {
					c.Tools = append(c.Tools, tool.ID)
				}
			}
			sort.Strings(c.Tools)
		}
	})
	plan.split = uniqueSorted(plan.split, d.endTemporary(plan.cfg, removed))
	for _, tool := range own {
		if d.offers(plan.cfg, tool) {
			plan.remaining++
		}
	}
	return plan
}

// splitList returns the tools list without the removed tools, and the prefix entries it replaced by the exact IDs
// of the other tools they cover that keeps holds for.
func (d *decisionState) splitList(list []string, removed map[string]bool, keeps func(config.ToolMetadata) bool) (
	next, split []string) {
	next = []string{}
	for _, entry := range list {
		if !config.IsToolPrefix(entry) {
			if !removed[entry] {
				next = append(next, entry)
			}
			continue
		}
		covered := d.covered(entry)
		if !slices.ContainsFunc(covered, func(tool config.ToolMetadata) bool { return removed[tool.ID] }) {
			next = append(next, entry)
			continue
		}
		split = append(split, entry)
		for _, tool := range covered {
			if keeps(tool) && !slices.Contains(next, tool.ID) {
				next = append(next, tool.ID)
			}
		}
	}
	return next, split
}

// removalHolds is the check before saving: the connection offers none of the removed tools any more and
// still offers every other tool it offered, each until the same end.
func (d *decisionState) removalHolds(plan removePlan) bool {
	for _, at := range d.limitEnds(d.cfg, plan.cfg) {
		for _, tool := range d.ownTools() {
			want := d.offersAt(d.cfg, tool, at) && !slices.Contains(plan.removed, tool.ID)
			if d.offersAt(plan.cfg, tool, at) != want {
				return false
			}
		}
	}
	return true
}

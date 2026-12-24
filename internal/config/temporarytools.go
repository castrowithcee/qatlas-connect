package config

import (
	"cmp"
	"slices"
	"time"
)

// temporaryToolsField is the key of Connection.TemporaryTools in the file.
const temporaryToolsField = "temporary_tools"

// TemporaryTool offers one tool, or the tools of a prefix, of a connection until an instant, on top of what the
// connection selects. Until has the format of Connection.ActiveUntil and is kept as read, so a past or
// unreadable end stays loadable; such an entry offers nothing.
type TemporaryTool struct {
	// Tool is an exact tool ID or a prefix, spelled and judged like an entry of Connection.Tools.
	Tool  string `yaml:"tool"`
	Until string `yaml:"until"`
}

// Running reports whether the entry still offers its tools at now. An end that does not read counts as past.
func (t TemporaryTool) Running(now time.Time) bool {
	at, err := ParseExpiryTime(t.Until)
	return err == nil && now.Before(at)
}

// UntilCanonical is the end like Connection.ActiveUntilCanonical.
func (t TemporaryTool) UntilCanonical() string { return canonicalExpiry(t.Until) }

// RunningTools returns the entries of TemporaryTools that run at now, as entries of a tools list.
func (c Connection) RunningTools(now time.Time) []string {
	var running []string
	for _, entry := range c.TemporaryTools {
		if entry.Running(now) {
			running = append(running, entry.Tool)
		}
	}
	return running
}

// WithoutExpiredTools returns c without the temporary tools that no longer run at now, those with an end that
// does not read included. The entries are part of the approval scope, so only a save that changes the scope
// anyway may drop them.
func (c Connection) WithoutExpiredTools(now time.Time) Connection {
	var kept []TemporaryTool
	for _, entry := range c.TemporaryTools {
		if entry.Running(now) {
			kept = append(kept, entry)
		}
	}
	c.TemporaryTools = kept
	return c
}

// canonicalTemporary returns entries as the file keeps them, each end in the form of FormatActiveUntil.
func canonicalTemporary(entries []TemporaryTool) []TemporaryTool {
	out := slices.Clone(entries)
	for i := range out {
		out[i].Until = canonicalExpiry(out[i].Until)
	}
	return out
}

// TemporaryRelease is one temporary tool of a resolved connection: the entry in canonical form and the effects
// of the tools it covers in this build. The effects bind an approval of a prefix the way ConnectionEffects does
// for a tools list.
type TemporaryRelease struct {
	TemporaryTool
	Effects []Effect
}

// temporaryReleases returns the temporary tools of the named connection, expired ones included, sorted.
func (c *Config) temporaryReleases(name string) []TemporaryRelease {
	conn := c.Connections[name]
	if len(conn.TemporaryTools) == 0 {
		return nil
	}
	metadata := c.sharedMetadata(c.Services[conn.Service].Provider)
	var out []TemporaryRelease
	for _, entry := range canonicalTemporary(conn.TemporaryTools) {
		out = append(out, TemporaryRelease{TemporaryTool: entry, Effects: EffectsOfTools(metadata, []string{entry.Tool})})
	}
	slices.SortFunc(out, func(a, b TemporaryRelease) int {
		return cmp.Or(cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Until, b.Until))
	})
	return out
}

// ApplyRunningTools completes r, which Resolve returned, with the temporary tools that run at now and the token
// scopes they need. Resolve reads no clock, so whoever hands r to a provider calls this first.
func (c *Config) ApplyRunningTools(r *Resolved, now time.Time) {
	r.RunningTools = c.Connections[r.Name].RunningTools(now)
	r.TokenScopes = c.TokenScopes(r.Name, now)
}

// ListedTools returns the entries that name tools of the connection: its tools list and the temporary tools
// that run for this call. It says nothing about what the effects offer.
func (r *Resolved) ListedTools() []string { return slices.Concat(r.Tools, r.RunningTools) }

// validateTemporaryTools checks the temporary tools of a connection like the entries of a tools list, and that
// each has an end that reads. A past end is no problem: the entry only offers nothing any more.
func (c *Config) validateTemporaryTools(name, provider string, metadata ProviderMetadata, report func(Problem)) {
	var tools []string
	for i, entry := range c.Connections[name].TemporaryTools {
		tools = append(tools, entry.Tool)
		if _, err := ParseExpiryTime(entry.Until); err != nil {
			report(problem(SectionConnections, name, temporaryToolsField, CodeInvalidTemporaryEnd,
				"the end of entry %d is invalid: %v", i+1, err).refined(temporaryToolsField).at(i + 1))
		}
	}
	c.validateTools(name, provider, temporaryToolsField, tools, metadata, report)
}

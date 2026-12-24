package config

import (
	"fmt"
	"slices"
)

// ToolWarnings names every former provider or tool ID that loading read as its current name, then every
// tools entry that a provider has removed, one line per entry, removed ones sorted by connection, then every
// key of defaults.connections that no call asks for. Such an entry stays valid, so an older file keeps working.
func (c *Config) ToolWarnings() []string {
	var warnings []string
	for _, renaming := range c.renamings {
		warnings = append(warnings, renaming.warning())
	}
	for _, name := range sortedKeys(c.Connections) {
		conn := c.Connections[name]
		metadata, _ := c.ProviderMetadata(c.Services[conn.Service].Provider)
		removed := func(field, tool string) {
			if slices.Contains(metadata.RemovedTools, tool) {
				warnings = append(warnings, fmt.Sprintf("connections.%s.%s: tool %q was removed from qconnect "+
					"and is ignored", name, field, tool))
			}
		}
		for _, tool := range conn.Tools {
			removed("tools", tool)
		}
		for _, entry := range conn.TemporaryTools {
			removed(temporaryToolsField, entry.Tool)
		}
	}
	return append(warnings, c.defaultKeyWarnings()...)
}

// defaultKeyWarnings names every key of defaults.connections that is neither a registered provider nor a
// registered tool.
func (c *Config) defaultKeyWarnings() []string {
	known, removed := map[string]bool{}, map[string]bool{}
	for _, metadata := range c.providerCatalog().ProviderMetadataAll() {
		known[metadata.ID] = true
		for _, tool := range metadata.Tools {
			known[tool.ID] = true
		}
		for _, tool := range metadata.RemovedTools {
			removed[tool] = true
		}
	}
	var warnings []string
	for _, key := range sortedKeys(c.Defaults.Connections) {
		switch {
		case known[key]:
		case removed[key]:
			warnings = append(warnings, fmt.Sprintf("defaults.connections: tool %q was removed from qconnect and "+
				"the entry has no effect", key))
		default:
			warnings = append(warnings, fmt.Sprintf("defaults.connections: %q is neither a provider nor a tool and "+
				"the entry has no effect", key))
		}
	}
	return warnings
}

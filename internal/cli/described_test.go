package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

// A list tool that explains entry fields must name the described ones once its compact contract grows.
func TestLargeListToolsNameDescribedFields(t *testing.T) {
	const limit = 8000
	registry := sharedRegistry()
	for _, metadata := range registry.ProviderMetadataAll() {
		for _, tool := range metadata.Tools {
			d, _, ok := registry.Lookup(tool.ID)
			if !ok || len(d.DescribedFields) > 0 {
				continue
			}
			members := application.SelectableFields(d)
			var top struct{ Properties map[string]any }
			if json.Unmarshal(d.OutputSchema, &top) != nil {
				t.Fatalf("%s: unreadable output schema", d.ID)
			}
			// Registration accepts described fields only for entry members with a text, so a tool whose field
			// table explains none has nothing to select.
			explainsEntries := false
			for _, field := range d.Fields {
				_, member, listed := strings.Cut(field.Name, "[].")
				if !listed {
					_, isTop := top.Properties[field.Name]
					member, listed = field.Name, !isTop
				}
				explainsEntries = explainsEntries || listed && field.Description != "" && slices.Contains(members, member)
			}
			if !explainsEntries {
				continue
			}
			encoded, err := json.Marshal(application.Compact(application.PublishedDescriptor(d)))
			if err != nil {
				t.Fatal(err)
			}
			if len(encoded) > limit {
				t.Errorf("%s: compact contract has %d characters, above %d: set DescribedFields", d.ID, len(encoded), limit)
			}
		}
	}
}

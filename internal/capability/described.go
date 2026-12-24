package capability

import (
	"encoding/json"
	"fmt"
	"strings"
)

// validateDescribedFields checks that every described field is a distinct member of the entries of the one
// result list and has a text in Fields, which is what the compact contract prints for it.
func (d Descriptor) validateDescribedFields() error {
	if len(d.DescribedFields) == 0 {
		return nil
	}
	if err := uniqueNames("described field", len(d.DescribedFields), func(i int) string { return d.DescribedFields[i] }); err != nil {
		return fmt.Errorf("operation %q: %w", d.ID, err)
	}
	var output struct {
		Properties map[string]struct {
			Type  string `json:"type"`
			Items struct {
				Type       string                     `json:"type"`
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"items"`
		} `json:"properties"`
	}
	if json.Unmarshal(d.OutputSchema, &output) != nil {
		return fmt.Errorf("operation %q: output schema cannot be read", d.ID)
	}
	var entries map[string]json.RawMessage
	lists := 0
	for _, property := range output.Properties {
		if property.Type == "array" && property.Items.Type == "object" {
			entries = property.Items.Properties
			lists++
		}
	}
	if lists != 1 || len(entries) == 0 {
		return fmt.Errorf("operation %q: described fields need a result with exactly one list of objects", d.ID)
	}
	texts := map[string]bool{}
	for _, field := range d.Fields {
		// A row of an entry member is named either by the member alone or with the list, such as items[].id.
		_, member, listed := strings.Cut(field.Name, "[].")
		if !listed {
			member = field.Name
		}
		texts[member] = texts[member] || field.Description != ""
	}
	for _, name := range d.DescribedFields {
		if _, ok := entries[name]; !ok {
			return fmt.Errorf("operation %q: described field %q is not a member of the list entries", d.ID, name)
		}
		if !texts[name] {
			return fmt.Errorf("operation %q: described field %q has no description in Fields", d.ID, name)
		}
	}
	return nil
}

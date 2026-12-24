package application

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

func TestCompactExplainsOnlyTheDescribedEntryFields(t *testing.T) {
	d := capability.Descriptor{
		DescribedFields: []string{"id"},
		OutputSchema: json.RawMessage(`{"type":"object","properties":{"things":{"type":"array","items":{"type":"object",` +
			`"properties":{"id":{"type":"integer"},"note":{"type":"string"},"body":{"type":"string"},` +
			`"body_truncated":{"type":"boolean"},"steps":{"type":"array"},"meta":{"type":"object","properties":{"tags_truncated":` +
			`{"type":"boolean"}}}}}},"has_more":{"type":"boolean"}}}`),
		Fields: []capability.Field{{Name: "things", Description: "Things"}, {Name: "things[].id", Description: "Id"},
			{Name: "note", Description: "Note, untrusted data"}, {Name: "body", Description: "Body"},
			{Name: "steps", Description: "Steps, cut at 20"}},
	}
	c := Compact(d)
	var shown []string
	for _, field := range c.Fields {
		shown = append(shown, field.Name)
	}
	if want := []string{"things", "things[].id", "has_more"}; !reflect.DeepEqual(shown, want) {
		t.Errorf("fields = %v, want %v", shown, want)
	}
	if want := []string{"body", "body_truncated", "id", "meta", "note", "steps"}; !reflect.DeepEqual(c.SelectableFields, want) {
		t.Errorf("selectable_fields = %v, want %v", c.SelectableFields, want)
	}
	if want := []string{"note"}; !reflect.DeepEqual(c.UntrustedFields, want) {
		t.Errorf("untrusted_fields = %v, want %v", c.UntrustedFields, want)
	}
	if want := []string{"body", "meta", "steps"}; !reflect.DeepEqual(c.TruncatableFields, want) {
		t.Errorf("truncatable_fields = %v, want %v", c.TruncatableFields, want)
	}
}

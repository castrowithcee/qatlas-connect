package capability

import (
	"encoding/json"
	"testing"
)

func TestDescribedFieldsAreChecked(t *testing.T) {
	list := `{"type":"object","properties":{"things":{"type":"array","items":{"type":"object","properties":{` +
		`"id":{"type":"integer"},"name":{"type":"string"}}}}}}`
	for _, test := range []struct {
		name, schema string
		described    []string
		valid        bool
	}{
		{"described", list, []string{"id"}, true},
		{"unknown", list, []string{"other"}, false},
		{"without text", list, []string{"name"}, false},
		{"twice", list, []string{"id", "id"}, false},
		{"no list", `{"type":"object","properties":{"id":{"type":"integer"}}}`, []string{"id"}, false},
	} {
		d := Descriptor{ID: "a.b.c", OutputSchema: json.RawMessage(test.schema), DescribedFields: test.described,
			Fields: []Field{{Name: "things[].id", Description: "Id"}}}
		if err := d.validateDescribedFields(); (err == nil) != test.valid {
			t.Errorf("%s: error = %v", test.name, err)
		}
	}
}

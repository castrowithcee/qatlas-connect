package application

import (
	"encoding/json"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// A selected member of a list entry keeps the members that tell whether it is complete.
func TestSelectionInAListKeepsTheTruncationMarkers(t *testing.T) {
	descriptor := capability.Descriptor{OutputSchema: json.RawMessage(`{"type":"object","properties":{` +
		`"issues":{"type":"array","items":{"type":"object","properties":{"number":{"type":"integer"}}}}}}`)}
	entry := `"title":"t","title_truncated":true,"number":1,"body":"b","body_truncated":true,` +
		`"labels":["l"],"labels_total_count":7`
	for _, tt := range []struct {
		fields []string
		want   string
	}{
		{[]string{"number", "body"}, `{"issues":[{"body":"b","body_truncated":true,"number":1}]}`},
		{[]string{"labels"}, `{"issues":[{"labels":["l"],"labels_total_count":7}]}`},
	} {
		var value any
		if err := json.Unmarshal([]byte(`{"issues":[{`+entry+`}]}`), &value); err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(selectFields(descriptor, tt.fields, false, value))
		if err != nil || string(got) != tt.want {
			t.Errorf("selectFields(%v) = %s (%v), want %s", tt.fields, got, err, tt.want)
		}
	}
}

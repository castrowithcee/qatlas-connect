package twentycrm

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestIgnoredArgumentsGoByTheKeyAlone(t *testing.T) {
	versioned := map[string]string{"b": "arg_b", "a": "arg_a", "c": "arg_c"}
	sent := map[string]any{"a": true, "b": "x"}
	for answer, want := range map[string][]string{
		`{}`:                  {"arg_a", "arg_b"},
		`{"a":null,"b":"y"}`:  nil,
		`{"a":false,"c":"z"}`: {"arg_b"},
	} {
		if got := ignoredArguments(sent, json.RawMessage(answer), versioned); !slices.Equal(got, want) {
			t.Errorf("%s: ignored = %v, want %v", answer, got, want)
		}
	}
}

package application

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

func namesDescriptor(schema string, arguments ...string) capability.Descriptor {
	d := capability.Descriptor{ID: "fake.pages.get", InputSchema: json.RawMessage(schema)}
	for _, name := range arguments {
		d.Arguments = append(d.Arguments, capability.Argument{Name: name})
	}
	return d
}

// A name is also recognized by its words, whole or abbreviated, and only when a single candidate fits.
func TestSuggestRecognizesWords(t *testing.T) {
	candidates := []string{"number", "state_reason", "repository", "method", "commit_title", "commit_message"}
	for name, want := range map[string]string{
		"issue_number": "number", "issueNumber": "number", "reason": "state_reason", "repo": "repository",
		"repo_name": "repository", "merge_method": "method", "commit": "", "re": "", "target": "", "owner": "", "": "",
		"___": "", strings.Repeat("number_", 20): "",
	} {
		if got := Suggest(name, candidates); got != want {
			t.Errorf("Suggest(%q) = %q, want %q", name, got, want)
		}
	}
}

// A refusal names every wrong argument of the top level at once, then the valid ones, required first.
func TestArgumentNamesAreRefusedTogether(t *testing.T) {
	pages := namesDescriptor(`{"type":"object","additionalProperties":false,"required":["number"],"properties":{`+
		`"repository":{"type":"string","x-form":"OWNER/REPO"},"number":{"type":"integer"},`+
		`"state":{"enum":["open","closed"]},"nested":{"type":"object","additionalProperties":false}}}`,
		"repository", "number", "state")
	const valid = "; valid arguments: number (required), repository:OWNER/REPO, state:open|closed, nested"
	for _, tt := range []struct {
		name       string
		descriptor capability.Descriptor
		raw, want  string
	}{
		{"one", pages, `{"issue_number":"s3cr3t"}`, `unknown argument "issue_number" (did you mean "number"?)` + valid},
		{"several", pages, `{"repo":"s3cr3t","owner":"s3cr3t","number":1}`,
			`unknown arguments "owner", "repo" (did you mean "repository"?)` + valid},
		{"control characters", pages, `{"a\u001b[31m\n\u202e":"s3cr3t"}`,
			`unknown argument "a\x1b[31m\n\u202e"` + valid},
		{"overlong", pages, `{"` + strings.Repeat("x", 5000) + `":"s3cr3t"}`,
			`unknown argument "` + strings.Repeat("x", 64) + `..."` + valid},
		{"no arguments", namesDescriptor(`{"type":"object","additionalProperties":false}`), `{"x":"s3cr3t"}`,
			`unknown argument "x"; fake.pages.get takes no arguments`},
		{"a nested name is left to the schema", pages, `{"number":1,"nested":{"x":"s3cr3t"}}`, `$.nested.x is not allowed`},
		{"no object", pages, `[]`, `$ must be object`},
		{"valid", pages, `{"number":1}`, ""},
		{"an open object", namesDescriptor(`{"type":"object"}`), `{"x":1}`, ""},
	} {
		err := validateArguments(tt.descriptor, json.RawMessage(tt.raw))
		if tt.want == "" {
			if err != nil {
				t.Errorf("%s: err = %v", tt.name, err)
			}
			continue
		}
		var invalid *InvalidRequestError
		if !errors.As(err, &invalid) || invalid.Message != tt.want {
			t.Errorf("%s: err = %v, want %q", tt.name, err, tt.want)
		}
	}
}

// Neither many wrong names nor a tool with many arguments floods the message.
func TestArgumentNamesMessageIsBounded(t *testing.T) {
	properties, given := map[string]any{}, map[string]any{}
	for i := range 100 {
		name := string(rune('a'+i/10)) + string(rune('a'+i%10))
		properties["valid_"+name] = map[string]any{"type": "string"}
		given["wrong_"+name] = 1
	}
	schema, _ := json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "properties": properties})
	raw, _ := json.Marshal(given)
	err := validateArguments(namesDescriptor(string(schema)), raw)
	if err == nil || !strings.Contains(err.Error(), `"wrong_aj", 90 more; valid arguments: valid_aa, `) ||
		!strings.HasSuffix(err.Error(), "valid_dj, 60 more") {
		t.Errorf("err = %v", err)
	}
}

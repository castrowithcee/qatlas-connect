package application

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"
)

func TestRedactResultMemberNames(t *testing.T) {
	const canary = "canary-value"
	redactor := &redact.Redactor{}
	redactor.Add(canary, "other-value", "title")
	for _, test := range []struct{ name, schema, value, want string }{
		{"free member", `{"type":"object"}`, `{"canary-value":"x","a-canary-value":1}`,
			`{"[redacted]":"x","a-[redacted]":1}`},
		{"member of the schema", `{"properties":{"title":{"type":"string"}}}`, `{"title":"title"}`,
			`{"title":"[redacted]"}`},
		{"named elsewhere only", `{"properties":{"title":{"type":"string"},"labels":{"type":"object"}}}`,
			`{"title":"x","labels":{"title":"y"}}`, `{"title":"x","labels":{"[redacted]":"y"}}`},
		{"named below items, anyOf and additionalProperties",
			`{"properties":{"rows":{"items":{"anyOf":[{"type":"null"},{"additionalProperties":{"properties":{"title":{}}}}]}}}}`,
			`{"rows":[{"canary-value":{"title":1,"other-value":2}}]}`,
			`{"rows":[{"[redacted]":{"title":1,"[redacted]":2}}]}`},
		{"names that become equal", `{"additionalProperties":true}`,
			`{"other-value":2,"canary-value":1,"[redacted]":0,"[redacted] (2)":9}`,
			`{"[redacted]":0,"[redacted] (2)":9,"[redacted] (3)":1,"[redacted] (4)":2}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			var value, want any
			if err := json.Unmarshal([]byte(test.value), &value); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(test.want), &want); err != nil {
				t.Fatal(err)
			}
			if got := redactResult(redactor, json.RawMessage(test.schema), value); !reflect.DeepEqual(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestRedactAgainCoversMemberNames(t *testing.T) {
	core := &Core{redactor: &redact.Redactor{}}
	core.redactor.Add("canary-value", "title")
	got, err := core.redactAgain(json.RawMessage(`{"properties":{"title":{}}}`),
		json.RawMessage(`{"title":1,"canary-value":2}`))
	if err != nil || string(got) != `{"[redacted]":2,"title":1}` {
		t.Errorf("redactAgain = %s, %v", got, err)
	}
}

package github

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-kit/redact"
)

func TestPullRequestCreateSendsSources(t *testing.T) {
	f, _, base := servePulls(t)
	red := &redact.Redactor{}
	cfg := coreChangeConfig(base)
	wide := cfg.Connections["repo"]
	wide.Target, wide.Targets = "", []string{repoTarget, "repos/octo-org/other"}
	cfg.Connections["both"] = wide
	core := application.New(registry(t), cfg, resolver(red, nil), red)

	for _, tt := range []struct {
		arguments string
		want      map[string]any
	}{
		{`{"title":"x","head":"feature","base":"main","repository":"octo-org/example"}`,
			map[string]any{"title": "x", "head": "feature", "base": "main"}},
		{`{"issue":42,"head":"feature","base":"main","repository":"octo-org/example"}`,
			map[string]any{"issue": float64(42), "head": "feature", "base": "main"}},
		{`{"title":"x","head":"Octo-Org:feature","head_repo":"octo-org/other","base":"main","repository":"octo-org/example"}`,
			map[string]any{"title": "x", "head": "Octo-Org:feature", "head_repo": "octo-org/other", "base": "main"}},
	} {
		before := len(f.recorded())
		if _, err := invoke(t, core, pullsCreate.ID, "both", tt.arguments, true); err != nil {
			t.Errorf("%s = %v", tt.arguments, err)
			continue
		}
		requests := f.recorded()[before:]
		if len(requests) != 1 || requests[0].method != http.MethodPost || !reflect.DeepEqual(requests[0].body, tt.want) {
			t.Errorf("%s sent %+v, want one POST of %v", tt.arguments, requests, tt.want)
		}
	}
}

func TestPullRequestCreateRefusesSourcesBeforeIO(t *testing.T) {
	f, _, base := servePulls(t)
	red := &redact.Redactor{}
	cfg := coreChangeConfig(base)
	wide := cfg.Connections["repo"]
	wide.Target, wide.Targets = "", []string{"repos/octo-org/*", "repos/octocat/*"}
	wide.Exclude = []string{"repos/octo-org/secret"}
	cfg.Connections["wide"] = wide
	reads := 0
	core := application.New(registry(t), cfg, resolver(red, &reads), red)

	for _, tt := range []struct{ connection, arguments string }{
		{"repo", `"head":"feature","title":"x","head_repo":"octo-org/other"`},
		{"wide", `"head":"feature","title":"x","head_repo":"octo-org/secret"`},
		{"wide", `"head":"feature","title":"x","head_repo":"octocat/example"`},
		{"wide", `"head":"feature","title":"x","head_repo":"other"`},
		{"wide", `"title":"x","head":"octocat:feature","head_repo":"octo-org/other"`},
		{"wide", `"head":"feature","issue":42,"title":"x"`},
		{"wide", `"head":"feature","issue":42,"body":""`},
		{"wide", `"head":"feature","issue":0`},
		{"wide", `"head":"feature","draft":true`},
	} {
		arguments := `{"base":"main","repository":"octo-org/example",` + tt.arguments + `}`
		_, err := invoke(t, core, pullsCreate.ID, tt.connection, arguments, true)
		if !isInvalidRequest(err) || reads != 0 || len(f.recorded()) != 0 {
			t.Errorf("%s %s = %v, want a refusal before any request", tt.connection, arguments, err)
		}
	}
}

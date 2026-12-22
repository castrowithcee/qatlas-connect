package github

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// A source from a fork is admitted only where its owner lies inside the targets of the connection and the fork
// is not excluded; a refusal sends nothing and does not name the owner.
func TestPullRequestCreateKeepsTheSourceOwnerInReach(t *testing.T) {
	f, _, base := servePulls(t)
	cfg := coreChangeConfig(base)
	wide := cfg.Connections["repo"]
	wide.Target, wide.Targets = "", []string{repoTarget, "users/octocat"}
	cfg.Connections["repo-and-fork"] = wide
	wide.Exclude = []string{"repos/octocat/example"}
	cfg.Connections["fork-excluded"] = wide
	reads := 0
	red := &redact.Redactor{}
	core := application.New(registry(t), cfg, resolver(red, &reads), red)

	create := func(connection, head string) error {
		_, err := invoke(t, core, pullsCreate.ID, connection,
			`{"title":"x","head":"`+head+`","base":"main","repository":"octo-org/example"}`, true)
		return err
	}
	for _, tt := range []struct{ connection, head string }{
		{"repo", "octocat:feature"}, {"repo-and-fork", "other:feature"}, {"fork-excluded", "octocat:feature"},
	} {
		before := len(f.recorded())
		err := create(tt.connection, tt.head)
		login, _, _ := strings.Cut(tt.head, ":")
		if !isInvalidRequest(err) || strings.Contains(err.Error(), login) || reads != 0 || len(f.recorded()) != before {
			t.Errorf("%s %s = %v, want a refusal before any request", tt.connection, tt.head, err)
		}
	}
	for _, tt := range []struct{ connection, head string }{
		{"repo", "feature"}, {"repo", "Octo-Org:feature"}, {"repo-and-fork", "octocat:feature"},
	} {
		if err := create(tt.connection, tt.head); err != nil {
			t.Errorf("%s %s = %v", tt.connection, tt.head, err)
		}
	}
}

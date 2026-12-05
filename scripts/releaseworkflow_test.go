package scripts

import (
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type releaseJob struct {
	Permissions map[string]string `yaml:"permissions"`
	Steps       []struct {
		Uses string `yaml:"uses"`
		Run  string `yaml:"run"`
	} `yaml:"steps"`
}

type releaseWorkflow struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Concurrency struct {
		CancelInProgress bool `yaml:"cancel-in-progress"`
	} `yaml:"concurrency"`
	Jobs map[string]releaseJob `yaml:"jobs"`
}

func loadReleaseWorkflow(t *testing.T) releaseWorkflow {
	t.Helper()
	data, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	var wf releaseWorkflow
	if err := yaml.Unmarshal(data, &wf); err != nil {
		t.Fatal(err)
	}
	return wf
}

// TestReleaseWorkflowTrigger pins the only way to a release: a manual start, no write access by default and
// no cancelling of a running release.
func TestReleaseWorkflowTrigger(t *testing.T) {
	wf := loadReleaseWorkflow(t)
	var triggers []string
	for k := range wf.On {
		triggers = append(triggers, k)
	}
	if !slices.Equal(triggers, []string{"workflow_dispatch"}) {
		t.Errorf("release.yml triggers = %v, want only workflow_dispatch", triggers)
	}
	if len(wf.Permissions) != 0 {
		t.Errorf("top-level permissions = %v, want none", wf.Permissions)
	}
	if wf.Concurrency.CancelInProgress {
		t.Error("a running release must never be cancelled")
	}
}

// TestReleaseWorkflowWriters pins that only the tag job and publish may write contents, that the tag job
// runs no project code and that no run script interpolates an expression.
func TestReleaseWorkflowWriters(t *testing.T) {
	wf := loadReleaseWorkflow(t)
	var writers []string
	for name, job := range wf.Jobs {
		for perm, level := range job.Permissions {
			if level != "write" {
				continue
			}
			if perm != "contents" {
				t.Errorf("job %s has write permission %s", name, perm)
			}
			writers = append(writers, name)
		}
		for _, step := range job.Steps {
			if strings.Contains(step.Run, "${{") {
				t.Errorf("job %s interpolates an expression into a run script", name)
			}
		}
	}
	slices.Sort(writers)
	if !slices.Equal(writers, []string{"publish", "tag"}) {
		t.Errorf("jobs with write access = %v, want [publish tag]", writers)
	}
	for _, step := range wf.Jobs["tag"].Steps {
		if strings.HasPrefix(step.Uses, "actions/checkout") {
			t.Error("the tag job must not check out project code")
		}
	}
}

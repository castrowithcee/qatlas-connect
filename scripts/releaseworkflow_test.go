package scripts

import (
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type releaseJob struct {
	Needs       yaml.Node         `yaml:"needs"`
	If          string            `yaml:"if"`
	Permissions map[string]string `yaml:"permissions"`
	Steps       []struct {
		Uses string `yaml:"uses"`
		Run  string `yaml:"run"`
	} `yaml:"steps"`
}

type releaseWorkflow struct {
	RunName string `yaml:"run-name"`
	On      map[string]struct {
		Inputs map[string]struct {
			Default any `yaml:"default"`
		} `yaml:"inputs"`
	} `yaml:"on"`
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
	if want := "${{ inputs.dry_run && 'Dry run' || 'Release' }} ${{ inputs.version }}"; wf.RunName != want {
		t.Errorf("run-name = %q, want %q, so that every run names its kind and version", wf.RunName, want)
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

// needs returns the jobs a job waits for, written as one name or as a list.
func (j releaseJob) needs(t *testing.T) []string {
	t.Helper()
	var list []string
	if j.Needs.Kind == yaml.ScalarNode {
		return []string{j.Needs.Value}
	}
	if err := j.Needs.Decode(&list); err != nil {
		t.Fatal(err)
	}
	return list
}

// TestReleaseWorkflowTagsLast pins that a failed build never spends a version: the tag follows build and sign,
// publish follows the tag, a dry run is the default and signs nothing, so no later job runs either.
func TestReleaseWorkflowTagsLast(t *testing.T) {
	wf := loadReleaseWorkflow(t)
	if got := wf.On["workflow_dispatch"].Inputs["dry_run"].Default; got != true {
		t.Errorf("dry_run default = %v, want true", got)
	}
	if got := wf.Jobs["sign"].If; got != "${{ !inputs.dry_run }}" {
		t.Errorf("sign runs if %q, want only without a dry run", got)
	}
	for job, want := range map[string]string{"build": "gate", "sign": "build", "tag": "sign", "publish": "tag"} {
		if !slices.Contains(wf.Jobs[job].needs(t), want) {
			t.Errorf("job %s needs %v, want %s among them", job, wf.Jobs[job].needs(t), want)
		}
	}
	if slices.Contains(wf.Jobs["build"].needs(t), "tag") {
		t.Error("build must not wait for the tag")
	}
}

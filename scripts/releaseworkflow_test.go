package scripts

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type releaseJob struct {
	Needs       yaml.Node         `yaml:"needs"`
	If          string            `yaml:"if"`
	Uses        string            `yaml:"uses"`
	Permissions map[string]string `yaml:"permissions"`
	With        map[string]string `yaml:"with"`
	Secrets     map[string]string `yaml:"secrets"`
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

// run returns all run scripts of a job.
func (j releaseJob) run() string {
	var scripts []string
	for _, step := range j.Steps {
		scripts = append(scripts, step.Run)
	}
	return strings.Join(scripts, "\n")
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

// TestReleaseWorkflowTrigger pins the only way to a release: a manual start that is a dry run by default, no
// write access by default and no cancelling of a running release.
func TestReleaseWorkflowTrigger(t *testing.T) {
	wf := loadReleaseWorkflow(t)
	if triggers := slices.Collect(maps.Keys(wf.On)); !slices.Equal(triggers, []string{"workflow_dispatch"}) {
		t.Errorf("release.yml triggers = %v, want only workflow_dispatch", triggers)
	}
	if got := wf.On["workflow_dispatch"].Inputs["dry_run"].Default; got != true {
		t.Errorf("dry_run default = %v, want true", got)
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

// TestReleaseWorkflowWriters pins that only the tag job and the kit's release may write contents, that the tag
// job runs no project code, creates an annotated tag and never moves one, and that no run script interpolates
// an expression.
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
		if strings.Contains(job.run(), "${{") {
			t.Errorf("job %s interpolates an expression into a run script", name)
		}
	}
	slices.Sort(writers)
	if !slices.Equal(writers, []string{"release", "tag"}) {
		t.Errorf("jobs with write access = %v, want [release tag]", writers)
	}
	tag := wf.Jobs["tag"]
	for _, step := range tag.Steps {
		if step.Uses != "" {
			t.Errorf("the tag job must run no action, found %s", step.Uses)
		}
	}
	run := tag.run()
	if !strings.Contains(run, "/git/tags") || !strings.Contains(run, "--method POST \"repos/$GITHUB_REPOSITORY/git/refs\"") {
		t.Error("the tag job must create an annotated tag and its ref")
	}
	for _, forbidden := range []string{"PATCH", "DELETE", "force", "go run", "scripts/"} {
		if strings.Contains(run, forbidden) {
			t.Errorf("the tag job contains %q", forbidden)
		}
	}
}

// TestReleaseWorkflowOrder pins gate, trial build, tag, release: a failed build never spends a version, and a
// dry run tags nothing.
func TestReleaseWorkflowOrder(t *testing.T) {
	wf := loadReleaseWorkflow(t)
	if got := slices.Sorted(maps.Keys(wf.Jobs)); !slices.Equal(got, []string{"build", "gate", "release", "tag"}) {
		t.Fatalf("jobs = %v", got)
	}
	for job, want := range map[string][]string{"build": {"gate"}, "tag": {"gate", "build"}, "release": {"gate", "tag"}} {
		if got := wf.Jobs[job].needs(t); !slices.Equal(got, want) {
			t.Errorf("job %s needs %v, want %v", job, got, want)
		}
	}
	for job, want := range map[string]string{
		"gate":    "",
		"build":   "${{ !inputs.dry_run }}",
		"tag":     "${{ !inputs.dry_run }}",
		"release": "${{ !cancelled() && needs.gate.result == 'success' && (inputs.dry_run || needs.tag.result == 'success') }}",
	} {
		if got := wf.Jobs[job].If; got != want {
			t.Errorf("job %s runs if %q, want %q", job, got, want)
		}
	}
	if !strings.Contains(wf.Jobs["gate"].run(), "go run ./cmd/releasegate") {
		t.Error("the gate job must run cmd/releasegate")
	}
}

// TestReleaseWorkflowKit pins the reusable workflow to a full commit, the names handed to it and the same names
// in the trial build.
func TestReleaseWorkflowKit(t *testing.T) {
	wf := loadReleaseWorkflow(t)
	release := wf.Jobs["release"]
	pin := regexp.MustCompile(`^castrowithcee/qatlas-kit/\.github/workflows/release\.yml@[0-9a-f]{40}$`)
	if !pin.MatchString(release.Uses) {
		t.Errorf("release uses %q, want the kit workflow pinned to a full commit", release.Uses)
	}
	want := map[string]string{
		"program": "qconnect", "namespace": releaseNamespace, "signature-asset": releaseSignature, "environment": "release",
		"dry-run": "${{ inputs.dry_run }}", "version": "${{ needs.gate.outputs.version }}",
		"commit": "${{ !inputs.dry_run && needs.gate.outputs.commit || '' }}",
	}
	if !maps.Equal(release.With, want) {
		t.Errorf("release with = %v, want %v", release.With, want)
	}
	if secrets := map[string]string{"RELEASE_SIGNING_KEY": "${{ secrets.RELEASE_SIGNING_KEY }}"}; !maps.Equal(release.Secrets, secrets) {
		t.Errorf("release secrets = %v", release.Secrets)
	}
	for _, arg := range []string{
		"qatlas-kit/cmd/releasebuild", "-config release.json", "-program qconnect", "-namespace " + releaseNamespace,
		"-signature-asset " + releaseSignature, "-allowed-signers .github/release-allowed-signers",
	} {
		if !strings.Contains(wf.Jobs["build"].run(), arg) {
			t.Errorf("the trial build lacks %q", arg)
		}
	}
}

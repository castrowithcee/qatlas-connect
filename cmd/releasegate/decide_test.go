package main

import (
	"errors"
	"testing"
)

const sha = "0e1af1dcb280fc508254112159aff5b1d078010d"

func finalRun(n int64, status, conclusion string) workflowRun {
	return workflowRun{HeadSHA: sha, HeadBranch: "main", Path: ".github/workflows/final-check.yml",
		RunNumber: n, Status: status, Conclusion: conclusion, HTMLURL: "https://example.test/run"}
}

type decideCase struct {
	name    string
	version string
	ref     string
	commit  string // empty: sha
	exists  bool
	tagErr  error
	offMain bool
	mainErr error
	runs    []workflowRun
	runsErr error
	reason  string // empty: approved
}

func checkDecide(t *testing.T, tests []decideCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			version, ref, commit := tt.version, tt.ref, tt.commit
			if commit == "" {
				commit = sha
			}
			if version == "" {
				version = "v1.2.3"
			}
			if ref == "" {
				ref = releaseRef
			}
			err := decide(version, ref, commit, lookups{
				tagExists: func() (bool, error) { return tt.exists, tt.tagErr },
				onMain:    func() (bool, error) { return !tt.offMain, tt.mainErr },
				runs:      func() ([]workflowRun, error) { return tt.runs, tt.runsErr },
			})
			if tt.reason == "" {
				if err != nil {
					t.Fatalf("decide = %v, want approval", err)
				}
				return
			}
			r, ok := errors.AsType[*refusal](err)
			if !ok || r.reason != tt.reason {
				t.Fatalf("decide = %v, want refusal %q", err, tt.reason)
			}
		})
	}
}

// TestDecideRequest covers the checks before the status: version, ref, commit and tag.
func TestDecideRequest(t *testing.T) {
	green := []workflowRun{finalRun(1, "completed", "success")}
	checkDecide(t, []decideCase{
		{name: "green", runs: green},
		{name: "green prerelease", version: "v1.2.3-rc.1", runs: green},
		{name: "not on main", ref: "refs/heads/task/x", runs: green, reason: reasonRef},
		{name: "tag exists", exists: true, runs: green, reason: reasonTagExists},
		{name: "invalid version", version: "1.2.3", runs: green, reason: reasonVersion},
		{name: "empty version", version: " ", reason: reasonVersion},
		{name: "unreadable tag", tagErr: errors.New("boom"), runs: green, reason: reasonUnreadable},
		{name: "unreadable runs", runsErr: errors.New("boom"), reason: reasonUnreadable},
		{name: "short commit", commit: "0e1af1dc", runs: green, reason: reasonCommit},
		{name: "uppercase commit", commit: "0E1AF1DCB280FC508254112159AFF5B1D078010D", runs: green, reason: reasonCommit},
		{name: "commit not on main", offMain: true, runs: green, reason: reasonNotOnMain},
		{name: "unreadable main", mainErr: errors.New("boom"), runs: green, reason: reasonUnreadable},
	})
}

// TestDecideStatus covers the final check runs: only the newest one on main for this commit counts.
func TestDecideStatus(t *testing.T) {
	ci := finalRun(9, "completed", "success")
	ci.Path = ".github/workflows/ci.yml"
	branch := finalRun(9, "completed", "success")
	branch.HeadBranch = "task/1-x"
	otherSHA := finalRun(9, "completed", "success")
	otherSHA.HeadSHA = "1111111111111111111111111111111111111111"
	suffixed := finalRun(1, "completed", "success")
	suffixed.Path += "@refs/heads/main"

	checkDecide(t, []decideCase{
		{name: "path with ref suffix", runs: []workflowRun{suffixed}},
		{name: "newest green after older failure", runs: []workflowRun{
			finalRun(3, "completed", "success"), finalRun(2, "completed", "failure")}},
		{name: "newest failed after older green", runs: []workflowRun{
			finalRun(2, "completed", "failure"), finalRun(1, "completed", "success")}, reason: reasonFailed},
		{name: "newest running after older green", runs: []workflowRun{
			finalRun(1, "completed", "success"), finalRun(2, "in_progress", "")}, reason: reasonRunning},
		{name: "no run", reason: reasonNoStatus},
		{name: "other commit only", runs: []workflowRun{otherSHA}, reason: reasonNoStatus},
		{name: "ci workflow only", runs: []workflowRun{ci}, reason: reasonNoStatus},
		{name: "other branch only", runs: []workflowRun{branch}, reason: reasonNoStatus},
		{name: "running", runs: []workflowRun{finalRun(1, "in_progress", "")}, reason: reasonRunning},
		{name: "queued", runs: []workflowRun{finalRun(1, "queued", "")}, reason: reasonRunning},
		{name: "failed", runs: []workflowRun{finalRun(1, "completed", "failure")}, reason: reasonFailed},
		{name: "cancelled", runs: []workflowRun{finalRun(1, "completed", "cancelled")}, reason: reasonFailed},
	})
}

package main

import (
	"bytes"
	"strings"
	"testing"
)

const sha = "0e1af1dcb280fc508254112159aff5b1d078010d"

func TestVerdict(t *testing.T) {
	mainRun := func(status, conclusion string) workflowRun {
		return workflowRun{HeadSHA: sha, HeadBranch: "main", Path: ".github/workflows/final-check.yml",
			Status: status, Conclusion: conclusion, HTMLURL: "https://example.test/run"}
	}
	ciRun := mainRun("completed", "success")
	ciRun.Path = ".github/workflows/ci.yml"
	branchRun := mainRun("completed", "success")
	branchRun.HeadBranch = "task/1-x"
	otherSHA := mainRun("completed", "success")
	otherSHA.HeadSHA = "1111111111111111111111111111111111111111"

	tests := []struct {
		name string
		runs []workflowRun
		ok   bool
		want string
	}{
		{"green on main", []workflowRun{mainRun("completed", "success")}, true, "final check passed on main"},
		{"green run among others", []workflowRun{mainRun("completed", "failure"), mainRun("completed", "success")},
			true, "final check passed on main"},
		{"no run", nil, false, "no final check on main"},
		{"other commit only", []workflowRun{otherSHA}, false, "no final check on main"},
		{"still running", []workflowRun{mainRun("in_progress", "")}, false, "is still running"},
		{"queued", []workflowRun{mainRun("queued", "")}, false, "is still running"},
		{"failed", []workflowRun{mainRun("completed", "failure")}, false, "ended with failure"},
		{"cancelled", []workflowRun{mainRun("completed", "cancelled")}, false, "ended with cancelled"},
		{"ref suffix in path", []workflowRun{withPath(mainRun("completed", "success"),
			".github/workflows/final-check.yml@refs/heads/main")}, true, "final check passed on main"},
		{"ci workflow only", []workflowRun{ciRun}, false, "no final check on main"},
		{"other branch only", []workflowRun{branchRun}, false, "only outside main"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, ok := verdict(sha, tt.runs)
			if ok != tt.ok || !strings.Contains(msg, tt.want) {
				t.Fatalf("verdict = %q, %v; want %q, %v", msg, ok, tt.want, tt.ok)
			}
			if !ok && !strings.HasSuffix(msg, nextStep) {
				t.Fatalf("refusal %q does not name the next step", msg)
			}
		})
	}
}

func withPath(r workflowRun, path string) workflowRun {
	r.Path = path
	return r
}

func TestRun(t *testing.T) {
	green := `{"total_count":1,"workflow_runs":[{"head_sha":"` + sha +
		`","head_branch":"main","path":".github/workflows/final-check.yml","status":"completed","conclusion":"success","html_url":"u"}]}`
	tests := []struct {
		name  string
		args  []string
		stdin string
		code  int
	}{
		{"green", []string{sha}, green, 0},
		{"refused", []string{sha}, `{"total_count":0,"workflow_runs":[]}`, 1},
		{"no sha", nil, green, 2},
		{"bad json", []string{sha}, "{", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			if code := run(tt.args, strings.NewReader(tt.stdin), &stderr); code != tt.code {
				t.Fatalf("run = %d, want %d; stderr %q", code, tt.code, stderr.String())
			}
		})
	}
}

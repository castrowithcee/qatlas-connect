package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const head = "2222222222222222222222222222222222222222"

// fakeGitHub answers like the GitHub REST API on loopback; tagStatus, runsStatus and jobsStatus are the
// HTTP statuses.
// sha is an ancestor of head, every other commit is unknown.
func fakeGitHub(t *testing.T, tagStatus, runsStatus, jobsStatus int, runs []checkRun) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/repos/o/r/git/ref/tags/v1.2.3":
			w.WriteHeader(tagStatus)
		case r.URL.Path == "/repos/o/r/compare/"+sha+"..."+head:
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "ahead"})
		case strings.HasPrefix(r.URL.Path, "/repos/o/r/compare/"):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/repos/o/r/actions/workflows/final-check.yml/runs" && r.URL.Query().Get("head_sha") == sha:
			w.WriteHeader(runsStatus)
			_ = json.NewEncoder(w).Encode(map[string]any{"workflow_runs": runsOf(runs)})
		case r.URL.Path == "/repos/o/r/actions/runs/101/jobs" && r.URL.Query().Get("filter") == "latest":
			w.WriteHeader(jobsStatus)
			_ = json.NewEncoder(w).Encode(map[string]any{"jobs": jobsOf(runs, 101)})
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestRun(t *testing.T) {
	green := []checkRun{finalRun(1, "completed", "success")}
	tests := []struct {
		name       string
		tagStatus  int
		runsStatus int
		jobsStatus int
		runs       []checkRun
		token      string
		head       string // GITHUB_SHA
		commit     string // COMMIT
		want       string // "version=v1.2.3\ncommit=<sha>" or "reason=<reason>"
	}{
		{"green", 404, 200, 200, green, "test-token", sha, "", "version=v1.2.3\ncommit=" + sha},
		{"green older commit", 404, 200, 200, green, "test-token", head, sha, "version=v1.2.3\ncommit=" + sha},
		{"commit not on main", 404, 200, 200, green, "test-token", head, "3333333333333333333333333333333333333333", "reason=not-on-main"},
		{"tag exists", 200, 200, 200, green, "test-token", sha, "", "reason=tag-exists"},
		{"tag unreadable", 500, 200, 200, green, "test-token", sha, "", "reason=unreadable"},
		{"tag forbidden", 403, 200, 200, green, "test-token", sha, "", "reason=unreadable"},
		{"runs unreadable", 404, 500, 200, nil, "test-token", sha, "", "reason=unreadable"},
		{"jobs unreadable", 404, 200, 500, green, "test-token", sha, "", "reason=unreadable"},
		{"failed", 404, 200, 200, []checkRun{finalRun(1, "completed", "failure")}, "test-token", sha, "", "reason=failed"},
		{"bad token", 404, 200, 200, green, "wrong", sha, "", "reason=unreadable"},
		{"no token", 404, 200, 200, green, "", sha, "", "reason=unreadable"},
		{"running", 404, 200, 200, []checkRun{finalRun(1, "in_progress", "")}, "test-token", sha, "", "reason=running"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := fakeGitHub(t, tt.tagStatus, tt.runsStatus, tt.jobsStatus, tt.runs)
			output := filepath.Join(t.TempDir(), "output")
			env := map[string]string{"VERSION": "v1.2.3", "COMMIT": tt.commit, "GITHUB_REF": releaseRef, "GITHUB_SHA": tt.head,
				"GITHUB_REPOSITORY": "o/r", "GITHUB_TOKEN": tt.token, "GITHUB_API_URL": url + "/", "GITHUB_OUTPUT": output}
			var out bytes.Buffer
			err := run(func(k string) string { return env[k] }, &out, http.DefaultTransport)
			got, _ := os.ReadFile(output)
			if strings.TrimSpace(string(got)) != tt.want {
				t.Fatalf("output %q, want %q; log %q", got, tt.want, out.String())
			}
			if (err == nil) != strings.HasPrefix(tt.want, "version=") {
				t.Fatalf("run error = %v for %q", err, tt.want)
			}
		})
	}
}

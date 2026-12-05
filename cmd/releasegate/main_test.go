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

// fakeGitHub answers like the GitHub REST API on loopback; tagStatus and runsStatus are the HTTP statuses.
func fakeGitHub(t *testing.T, tagStatus, runsStatus int, runs []workflowRun) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/repos/o/r/git/ref/tags/v1.2.3":
			w.WriteHeader(tagStatus)
		case r.URL.Path == "/repos/o/r/actions/workflows/final-check.yml/runs" && r.URL.Query().Get("head_sha") == sha:
			w.WriteHeader(runsStatus)
			_ = json.NewEncoder(w).Encode(map[string]any{"workflow_runs": runs})
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestRun(t *testing.T) {
	green := []workflowRun{finalRun(1, "completed", "success")}
	tests := []struct {
		name       string
		tagStatus  int
		runsStatus int
		runs       []workflowRun
		token      string
		want       string // "version=v1.2.3" or "reason=<reason>"
	}{
		{"green", 404, 200, green, "test-token", "version=v1.2.3"},
		{"tag exists", 200, 200, green, "test-token", "reason=tag-exists"},
		{"tag unreadable", 500, 200, green, "test-token", "reason=unreadable"},
		{"tag forbidden", 403, 200, green, "test-token", "reason=unreadable"},
		{"runs unreadable", 404, 500, nil, "test-token", "reason=unreadable"},
		{"bad token", 404, 200, green, "wrong", "reason=unreadable"},
		{"no token", 404, 200, green, "", "reason=unreadable"},
		{"running", 404, 200, []workflowRun{finalRun(1, "in_progress", "")}, "test-token", "reason=running"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := fakeGitHub(t, tt.tagStatus, tt.runsStatus, tt.runs)
			output := filepath.Join(t.TempDir(), "output")
			env := map[string]string{"VERSION": "v1.2.3", "GITHUB_REF": releaseRef, "GITHUB_SHA": sha,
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

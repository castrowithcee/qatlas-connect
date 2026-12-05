// Command releasegate decides whether a tagged commit may be released. It reads the runs for that commit, as
// the GitHub REST API lists them, from stdin and fails unless a run of the final check workflow on main
// concluded with success. A run of any other workflow, such as the pull request checks, never counts.
//
//	releasegate <commit-sha> < runs.json
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

type workflowRun struct {
	HeadSHA    string `json:"head_sha"`
	HeadBranch string `json:"head_branch"`
	Path       string `json:"path"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	HTMLURL    string `json:"html_url"`
}

type runList struct {
	Runs []workflowRun `json:"workflow_runs"`
}

const nextStep = "; tag a commit only after the final check has passed for it on main"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stderr))
}

func run(args []string, stdin io.Reader, stderr io.Writer) int {
	if len(args) != 1 || args[0] == "" {
		fmt.Fprintln(stderr, "usage: releasegate <commit-sha> < runs.json")
		return 2
	}
	var list runList
	if err := json.NewDecoder(stdin).Decode(&list); err != nil {
		fmt.Fprintf(stderr, "releasegate: read the final check runs: %v\n", err)
		return 2
	}
	msg, ok := verdict(args[0], list.Runs)
	fmt.Fprintln(stderr, "releasegate: "+msg)
	if !ok {
		return 1
	}
	return 0
}

// isFinalCheck reports whether a run's workflow path is the final check; the API may append "@<ref>".
func isFinalCheck(path string) bool {
	file, _, _ := strings.Cut(path, "@")
	return file == ".github/workflows/final-check.yml"
}

func verdict(sha string, runs []workflowRun) (string, bool) {
	var running, failed, otherBranch []workflowRun
	for _, r := range runs {
		switch {
		case r.HeadSHA != sha:
		case !isFinalCheck(r.Path):
		case r.HeadBranch != "main":
			otherBranch = append(otherBranch, r)
		case r.Status != "completed":
			running = append(running, r)
		case r.Conclusion == "success":
			return fmt.Sprintf("final check passed on main for %s: %s", sha, r.HTMLURL), true
		default:
			failed = append(failed, r)
		}
	}
	switch {
	case len(running) > 0:
		return fmt.Sprintf("final check on main is still running for %s: %s%s", sha, running[0].HTMLURL, nextStep), false
	case len(failed) > 0:
		r := failed[0]
		return fmt.Sprintf("final check on main ended with %s for %s: %s%s", r.Conclusion, sha, r.HTMLURL, nextStep), false
	case len(otherBranch) > 0:
		return fmt.Sprintf("final check ran for %s only outside main%s", sha, nextStep), false
	}
	return fmt.Sprintf("no final check on main for %s%s", sha, nextStep), false
}

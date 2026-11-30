// Command releasegate decides whether a tagged commit may be released. It reads the runs of the CI workflow
// for that commit, as the GitHub REST API lists them, from stdin and fails unless a run triggered by a push to
// main concluded with success. A run for a pull request head does not count, because a squash merge puts a
// different commit on main.
//
//	releasegate <commit-sha> < runs.json
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

type workflowRun struct {
	HeadSHA    string `json:"head_sha"`
	HeadBranch string `json:"head_branch"`
	Event      string `json:"event"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	HTMLURL    string `json:"html_url"`
}

type runList struct {
	Runs []workflowRun `json:"workflow_runs"`
}

const nextStep = "; tag a commit only after CI on main has passed for it"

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
		fmt.Fprintf(stderr, "releasegate: read the CI runs: %v\n", err)
		return 2
	}
	msg, ok := verdict(args[0], list.Runs)
	fmt.Fprintln(stderr, "releasegate: "+msg)
	if !ok {
		return 1
	}
	return 0
}

func verdict(sha string, runs []workflowRun) (string, bool) {
	var running, failed, prOnly []workflowRun
	for _, r := range runs {
		switch {
		case r.HeadSHA != sha:
		case r.Event != "push" || r.HeadBranch != "main":
			prOnly = append(prOnly, r)
		case r.Status != "completed":
			running = append(running, r)
		case r.Conclusion == "success":
			return fmt.Sprintf("CI passed on main for %s: %s", sha, r.HTMLURL), true
		default:
			failed = append(failed, r)
		}
	}
	switch {
	case len(running) > 0:
		return fmt.Sprintf("CI on main is still running for %s: %s%s", sha, running[0].HTMLURL, nextStep), false
	case len(failed) > 0:
		r := failed[0]
		return fmt.Sprintf("CI on main ended with %s for %s: %s%s", r.Conclusion, sha, r.HTMLURL, nextStep), false
	case len(prOnly) > 0:
		return fmt.Sprintf("CI ran for %s only as a pull request head, not after a push to main%s", sha, nextStep), false
	}
	return fmt.Sprintf("no CI run on main for %s%s", sha, nextStep), false
}

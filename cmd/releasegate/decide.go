package main

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	releaseRef = "refs/heads/main"
	finalCheck = ".github/workflows/final-check.yml"
	// finalCheckJob is the job of finalCheck that carries its verdict. The run's own conclusion also counts
	// the job that reports it, which says nothing about the commit.
	finalCheckJob = "final-check"
)

// versionPattern is the SemVer tag pattern of scripts/release.sh.
var versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

var shaPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

// workflowRun is the part of a workflow run the decision needs.
type workflowRun struct {
	ID         int64  `json:"id"`
	HeadSHA    string `json:"head_sha"`
	HeadBranch string `json:"head_branch"`
	Path       string `json:"path"`
	RunNumber  int64  `json:"run_number"`
	CreatedAt  string `json:"created_at"`
	Status     string `json:"status"`
	HTMLURL    string `json:"html_url"`
}

// workflowJob is the part of a job of a run the decision needs.
type workflowJob struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

// Reasons of a refusal. The workflow names a failing step after each, because the step names of a job can be
// read where the text of an annotation cannot.
const (
	reasonVersion    = "version"
	reasonRef        = "ref"
	reasonTagExists  = "tag-exists"
	reasonCommit     = "commit"
	reasonNotOnMain  = "not-on-main"
	reasonUnreadable = "unreadable"
	reasonNoStatus   = "no-status"
	reasonRunning    = "running"
	reasonFailed     = "failed"
)

// refusal is why a tag must not be created: reason is one of the constants above, msg the detail.
type refusal struct {
	reason, msg string
	err         error
}

func (r *refusal) Error() string { return r.msg }
func (r *refusal) Unwrap() error { return r.err }

func refuse(reason, format string, args ...any) *refusal {
	err := fmt.Errorf(format, args...)
	return &refusal{reason: reason, msg: err.Error(), err: errors.Unwrap(err)}
}

// lookups are the GitHub reads behind a decision.
type lookups struct {
	tagExists func() (bool, error)
	onMain    func() (bool, error)
	runs      func() ([]workflowRun, error)
	jobs      func(run int64) ([]workflowJob, error)
}

// decide returns nil when version may be tagged on sha, else a *refusal. The lookups run only after the cheap
// checks pass, so an invalid request never reaches the network.
func decide(version, ref, sha string, look lookups) error {
	if !versionPattern.MatchString(version) {
		return refuse(reasonVersion, "version %q is not a valid SemVer tag such as v1.2.3 or v1.2.3-rc.1", version)
	}
	if ref != releaseRef {
		return refuse(reasonRef, "the workflow started on %q, releases start only on %s", ref, releaseRef)
	}
	if !shaPattern.MatchString(sha) {
		return refuse(reasonCommit, "commit %q is not a full 40-digit lowercase SHA", sha)
	}
	exists, err := look.tagExists()
	if err != nil {
		return refuse(reasonUnreadable, "cannot determine whether tag %s exists: %w", version, err)
	}
	if exists {
		return refuse(reasonTagExists, "tag %s already exists", version)
	}
	onMain, err := look.onMain()
	if err != nil {
		return refuse(reasonUnreadable, "cannot determine whether %s is on main: %w", sha, err)
	}
	if !onMain {
		return refuse(reasonNotOnMain, "commit %s is not on main", sha)
	}
	list, err := look.runs()
	if err != nil {
		return refuse(reasonUnreadable, "cannot read the final check runs of %s: %w", sha, err)
	}
	return judge(sha, list, look.jobs)
}

// isFinalCheck reports whether a run's workflow path is the final check; the API may append "@<ref>".
func isFinalCheck(path string) bool {
	file, _, _ := strings.Cut(path, "@")
	return file == finalCheck
}

// judge looks only at the newest final check run on main for sha, so an old green run does not outvote a
// newer failed one, and there only at the job final-check. Runs of other workflows, other branches and other
// commits never count.
func judge(sha string, runs []workflowRun, jobs func(run int64) ([]workflowJob, error)) error {
	var onMain []workflowRun
	for _, r := range runs {
		if r.HeadSHA == sha && r.HeadBranch == "main" && isFinalCheck(r.Path) {
			onMain = append(onMain, r)
		}
	}
	if len(onMain) == 0 {
		return refuse(reasonNoStatus, "no final check on main for %s; release a commit only after the final check has passed for it", sha)
	}
	newest := slices.MaxFunc(onMain, func(a, b workflowRun) int {
		if a.RunNumber != b.RunNumber {
			return int(a.RunNumber - b.RunNumber)
		}
		return strings.Compare(a.CreatedAt, b.CreatedAt)
	})
	list, err := jobs(newest.ID)
	if err != nil {
		return refuse(reasonUnreadable, "cannot read the jobs of the newest final check on main for %s: %w", sha, err)
	}
	at := slices.IndexFunc(list, func(j workflowJob) bool { return j.Name == finalCheckJob })
	switch {
	case at < 0 && newest.Status != "completed":
		return refuse(reasonRunning, "the newest final check on main for %s is still %s: %s", sha, newest.Status, newest.HTMLURL)
	case at < 0:
		return refuse(reasonFailed, "the newest final check on main for %s has no job %s: %s", sha, finalCheckJob, newest.HTMLURL)
	case list[at].Status != "completed":
		return refuse(reasonRunning, "the job %s of the newest final check on main for %s is still %s: %s",
			finalCheckJob, sha, list[at].Status, newest.HTMLURL)
	case list[at].Conclusion != "success":
		return refuse(reasonFailed, "the newest final check on main for %s ended with %s: %s", sha, list[at].Conclusion, newest.HTMLURL)
	}
	return nil
}

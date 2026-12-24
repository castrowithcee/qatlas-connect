package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

type client struct {
	base, repo, token string
	http              *http.Client
}

// get returns the status code and body; only a transport or read error is an error here.
func (c *client) get(path string) (int, []byte, error) {
	req, err := http.NewRequest(http.MethodGet, c.base+"/repos/"+c.repo+path, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return resp.StatusCode, body, err
}

// tagExists tells a missing tag (404) from one that cannot be read: every other answer is an error, so the
// caller refuses instead of assuming the tag is free.
func (c *client) tagExists(version string) (bool, error) {
	path := "/git/ref/tags/" + url.PathEscape(version)
	status, _, err := c.get(path)
	switch {
	case err != nil:
		return false, err
	case status == http.StatusOK:
		return true, nil
	case status == http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("GET %s: HTTP %d", path, status)
}

// finalCheckRuns lists the runs of the final check workflow for sha on main, the API's own filter being
// repeated by judge.
func (c *client) finalCheckRuns(sha string) ([]workflowRun, error) {
	path := "/actions/workflows/final-check.yml/runs?per_page=100&branch=main&head_sha=" + url.QueryEscape(sha)
	status, body, err := c.get(path)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("GET %s: HTTP %d", path, status)
	}
	var list struct {
		Runs []workflowRun `json:"workflow_runs"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	return list.Runs, nil
}

// jobs lists the jobs of the newest attempt of a run.
func (c *client) jobs(run int64) ([]workflowJob, error) {
	path := fmt.Sprintf("/actions/runs/%d/jobs?filter=latest&per_page=100", run)
	status, body, err := c.get(path)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("GET %s: HTTP %d", path, status)
	}
	var list struct {
		Jobs []workflowJob `json:"jobs"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	return list.Jobs, nil
}

// onMain reports whether commit is head or an ancestor of head, the tip of main the run started on. An
// unknown commit (404) is not on main.
func (c *client) onMain(commit, head string) (bool, error) {
	path := "/compare/" + url.PathEscape(commit) + "..." + url.PathEscape(head)
	status, body, err := c.get(path)
	switch {
	case err != nil:
		return false, err
	case status == http.StatusNotFound:
		return false, nil
	case status != http.StatusOK:
		return false, fmt.Errorf("GET %s: HTTP %d", path, status)
	}
	var cmp struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &cmp); err != nil {
		return false, err
	}
	return cmp.Status == "ahead" || cmp.Status == "identical", nil
}

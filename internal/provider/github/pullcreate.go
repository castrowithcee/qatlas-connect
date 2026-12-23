package github

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

var pullsCreate = capability.Descriptor{
	ID:            Provider + ".pull-requests.create",
	Version:       2,
	DefaultFields: pullChangeFields,
	Title:         "Create a GitHub pull request",
	Description: "Open one pull request in a repository a connection allows; a repeated call opens " +
		"a second pull request",
	Tags:     []string{"github", "pulls", "pullrequests", "create"},
	Risk:     changeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider,
	InputSchema: inputSchema(`"title":`+titleSchema+`,"head":`+headSchema+`,"base":`+refSchema+`,"body":`+
		bodySchema+`,"draft":{"type":"boolean"},"maintainer_can_modify":{"type":"boolean"},`+
		`"head_repo":`+repoSchema+`,"issue":`+numberSchema, "head", "base"),
	OutputSchema: pullBaseOutput,
	Arguments: []capability.Argument{
		{Name: "title", Description: "Pull request title, 1 to 256 characters; required unless issue is given"},
		{Name: "head", Description: "Branch to merge, or LOGIN:branch for a fork", Required: true},
		{Name: "base", Description: "Branch to merge into", Required: true},
		{Name: "body", Description: "Pull request body in Markdown, at most 65536 characters; stored as given"},
		{Name: "draft", Description: "true opens it as a draft; false when omitted"},
		{Name: "maintainer_can_modify", Description: "true lets maintainers of the base repository push to " +
			"the head branch of a fork; GitHub's default when omitted"},
		{Name: "head_repo", Description: "OWNER/REPO holding the head branch, with the same owner as the " +
			"repository; for another repository of that organization"},
		{Name: "issue", Description: "Number of an issue of the repository to turn into this pull request; " +
			"cannot be undone. Give it instead of title and body"},
	},
	Fields: pullBaseFields,
	Examples: []capability.Example{{
		Description: "Open a pull request from a feature branch",
		Arguments:   json.RawMessage(`{"title":"Add retry logic","head":"feature/retry","base":"main"}`),
	}, {
		Description: "Turn an issue into a pull request",
		Arguments:   json.RawMessage(`{"issue":42,"head":"feature/retry","base":"main"}`),
	}},
}

func checkPullCreateArguments(a *pullArguments, bound target) error {
	if err := checkPullSubject(a); err != nil {
		return err
	}
	if err := checkPullSource(a.Head, bound, a.allowed); err != nil {
		return err
	}
	if err := checkPullHeadRepo(a.HeadRepo, a.Head, bound, a.allowed); err != nil {
		return err
	}
	if a.Base == "" || !validRef(a.Base) {
		return invalidRequest("base must be a branch name")
	}
	if a.Body != nil {
		if err := checkBoundedText("body", *a.Body, maxBodyLength); err != nil {
			return err
		}
	}
	return nil
}

// checkPullSubject requires either a title or the issue that supplies title and body.
func checkPullSubject(a *pullArguments) error {
	if a.Issue == 0 {
		return checkPullTitle("title", a.Title)
	}
	if a.Title != "" || a.Body != nil {
		return invalidRequest("issue supplies the title and body; leave title and body out")
	}
	if a.Issue < 1 || a.Issue > 1000000000 {
		return invalidRequest("issue must be a positive issue number")
	}
	return nil
}

// checkPullHeadRepo admits head_repo only under the bound owner and within the connection, and a LOGIN:branch
// head only with that same owner. The refusals never quote the value.
func checkPullHeadRepo(headRepo, head string, bound target, allowed allowlist) error {
	if headRepo == "" {
		return nil
	}
	if !validRepository(headRepo) {
		return invalidRequest("head_repo must be OWNER/REPO")
	}
	owner, repo, _ := strings.Cut(headRepo, "/")
	if !strings.EqualFold(owner, bound.owner) ||
		!allowed.allows(target{kind: kindRepository, owner: owner, repo: repo}) {
		return invalidRequest("head_repo must be a repository of the same owner that this connection allows")
	}
	if login, _, forked := strings.Cut(head, ":"); forked && !strings.EqualFold(login, owner) {
		return invalidRequest("head names another owner than head_repo")
	}
	return nil
}

// createPullRequest opens one pull request in the bound repository with exactly one request, which is never
// repeated.
func (c *Client) createPullRequest(ctx context.Context, a *pullArguments) (*PullRequest, error) {
	const op = "create pull request"
	payload := map[string]any{"head": a.Head, "base": a.Base}
	if a.Issue == 0 {
		payload["title"] = a.Title
	} else {
		payload["issue"] = a.Issue
	}
	if a.HeadRepo != "" {
		payload["head_repo"] = a.HeadRepo
	}
	if a.Body != nil {
		payload["body"] = *a.Body
	}
	if a.Draft != nil {
		payload["draft"] = *a.Draft
	}
	if a.MaintainerCanModify != nil {
		payload["maintainer_can_modify"] = *a.MaintainerCanModify
	}
	var raw pullJSON
	if err := c.pullChange(ctx, op, http.MethodPost, c.repoPath("pulls"), payload, &raw); err != nil {
		return nil, err
	}
	return raw.full(), nil
}

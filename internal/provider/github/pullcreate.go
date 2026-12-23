package github

import (
	"context"
	"encoding/json"
	"net/http"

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
		bodySchema+`,"draft":{"type":"boolean"},"maintainer_can_modify":{"type":"boolean"}`, "title", "head", "base"),
	OutputSchema: pullBaseOutput,
	Arguments: []capability.Argument{
		{Name: "title", Description: "Pull request title, 1 to 256 characters", Required: true},
		{Name: "head", Description: "Branch to merge, or LOGIN:branch for a fork", Required: true},
		{Name: "base", Description: "Branch to merge into", Required: true},
		{Name: "body", Description: "Pull request body in Markdown, at most 65536 characters; stored as given"},
		{Name: "draft", Description: "true opens it as a draft; false when omitted"},
		{Name: "maintainer_can_modify", Description: "true lets maintainers of the base repository push to " +
			"the head branch of a fork; GitHub's default when omitted"},
	},
	Fields: pullBaseFields,
	Examples: []capability.Example{{
		Description: "Open a pull request from a feature branch",
		Arguments:   json.RawMessage(`{"title":"Add retry logic","head":"feature/retry","base":"main"}`),
	}},
}

func checkPullCreateArguments(a *pullArguments, bound target) error {
	if err := checkPullTitle("title", a.Title); err != nil {
		return err
	}
	if err := checkPullSource(a.Head, bound, a.allowed); err != nil {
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

// createPullRequest opens one pull request in the bound repository with exactly one request, which is never
// repeated.
func (c *Client) createPullRequest(ctx context.Context, a *pullArguments) (*PullRequest, error) {
	const op = "create pull request"
	payload := map[string]any{"title": a.Title, "head": a.Head, "base": a.Base}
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

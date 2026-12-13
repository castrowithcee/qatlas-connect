package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// github.commit-statuses.create sets one legacy commit status, offered only where a connection's tools list
// names it. A status can satisfy the required checks of a branch protection, so every call is confirmed. The
// target address is stored by GitHub and never fetched here.

const commitStatusSensitivity = "github-commit-status"

const (
	maxStatusContextLength     = 255
	maxStatusDescriptionLength = 140
	maxStatusTargetURLLength   = 2048
)

const (
	commitStatusWritePermission = "GitHub refused this commit status; setting one needs repo:status or repo on a " +
		"classic token, or Commit statuses: read and write on a fine-grained token"
	commitStatusRejected = "GitHub rejected the commit status; the commit may not exist in this repository, or an " +
		"argument may be invalid for it; nothing was set"
)

var commitStatusStates = []string{"pending", "success", "error", "failure"}

var commitStatusesCreate = capability.Descriptor{
	ID:      Provider + ".commit-statuses.create",
	Version: 1,
	Title:   "Set a GitHub commit status",
	Description: "Set one status on a commit of a repository a connection allows, named by its full commit ID; " +
		"offered only where a connection's tools list names it. A status can satisfy the required checks of a " +
		"branch protection, so set it only for a check that really ran. Every call adds another status to the " +
		"commit, and a repeated call is not deduplicated; the target address is stored and never fetched",
	Tags:                  []string{"github", "commits", "commit-statuses", "create"},
	Risk:                  guardedRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent, commitStatusSensitivity),
	Provider:              Provider,
	RequiresToolAllowList: true,
	InputSchema: inputSchema(`"sha":{"type":"string","minLength":40,"maxLength":64},"state":{"type":"string",`+
		`"enum":["pending","success","error","failure"]},"context":{"type":"string","minLength":1,"maxLength":255},`+
		`"description":{"type":"string","maxLength":140},"target_url":{"type":"string","maxLength":2048}`,
		"sha", "state"),
	OutputSchema: json.RawMessage(objectSchema(statusDetailProperties)),
	Arguments: []capability.Argument{
		{Name: "sha", Description: "Full commit ID the status is set on", Required: true},
		{Name: "state", Description: "pending, success, error, or failure", Required: true},
		{Name: "context", Description: "Label that tells this status from the others, 1 to 255 characters; " +
			"GitHub uses default when omitted"},
		{Name: "description", Description: "Short description, at most 140 characters"},
		{Name: "target_url", Description: "http or https address of the details, at most 2048 characters; " +
			"stored, never fetched"},
	},
	Fields: commitStatusFields,
	Examples: []capability.Example{{Description: "Mark a commit as passing",
		Arguments: json.RawMessage(`{"sha":"0123456789abcdef0123456789abcdef01234567","state":"success",` +
			`"context":"ci/build"}`)}},
}

type commitStatusArguments struct {
	SHA         string  `json:"sha"`
	State       string  `json:"state"`
	Context     *string `json:"context"`
	Description *string `json:"description"`
	TargetURL   *string `json:"target_url"`
}

func checkCommitStatusText(name string, value *string, limit int, nonEmpty bool) error {
	if value == nil {
		return nil
	}
	if err := checkText(name, *value); err != nil {
		return err
	}
	if len([]rune(*value)) > limit || (nonEmpty && *value == "") {
		return invalidRequest(name + " must be plain text of at most " + strconv.Itoa(limit) + " characters")
	}
	return nil
}

func (a *commitStatusArguments) check() error {
	if !validCommitSHA(a.SHA) {
		return invalidRequest("sha must be a full commit ID")
	}
	valid := false
	for _, state := range commitStatusStates {
		valid = valid || a.State == state
	}
	if !valid {
		return invalidRequest("state must be pending, success, error, or failure")
	}
	if err := checkCommitStatusText("context", a.Context, maxStatusContextLength, true); err != nil {
		return err
	}
	if err := checkCommitStatusText("description", a.Description, maxStatusDescriptionLength, false); err != nil {
		return err
	}
	if a.TargetURL == nil {
		return nil
	}
	parsed, err := url.Parse(*a.TargetURL)
	if checkCommitStatusText("target_url", a.TargetURL, maxStatusTargetURLLength, true) != nil || err != nil ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return invalidRequest("target_url must be an http or https address of at most 2048 characters")
	}
	return nil
}

// createCommitStatus sends one request that is never repeated: a retry could add a second status.
func (c *Client) createCommitStatus(ctx context.Context, a *commitStatusArguments) (*CommitStatusDetail, error) {
	const op = "create commit status"
	body := map[string]any{"state": a.State}
	for key, value := range map[string]*string{"context": a.Context, "description": a.Description,
		"target_url": a.TargetURL} {
		if value != nil {
			body[key] = *value
		}
	}
	var raw statusDetailRaw
	if err := c.restChange(ctx, op, http.MethodPost, c.repoPath("statuses/"+url.PathEscape(a.SHA)), body, &raw); err != nil {
		var failure *provider.Error
		if errors.As(err, &failure) && failure.Message == rejectedMessage {
			refused := *failure
			refused.Message = commitStatusRejected
			return nil, &refused
		}
		return nil, actionsFailure(err, commitStatusWritePermission)
	}
	// The status exists once GitHub answered, so an answer that cannot be shown leaves the outcome open.
	if raw.ID == nil || *raw.ID < 1 {
		return nil, invalidResponse(op, true)
	}
	view := raw.project()
	return &view, nil
}

// commitStatusCreateHandler validates before the connection's secret is resolved.
func commitStatusCreateHandler(id string) capability.Handler {
	return func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
		raw json.RawMessage) (any, error) {
		var arguments commitStatusArguments
		if err := json.Unmarshal(raw, &arguments); err != nil {
			return nil, unreadable(id)
		}
		bound, err := selectTarget(resolved, kindRepository, raw)
		if err != nil {
			return nil, err
		}
		if err := arguments.check(); err != nil {
			return nil, err
		}
		client, err := openAt(ctx, resolved, secrets, red, bound)
		if err != nil {
			return nil, err
		}
		return bound.locate(client.createCommitStatus(ctx, &arguments))
	}
}

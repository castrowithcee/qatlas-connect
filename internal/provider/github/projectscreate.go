package github

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var projectsCreate = capability.Descriptor{
	ID:      Provider + ".projects.create",
	Version: 1,
	Title:   "Create a GitHub project",
	Description: "Create one empty project of a user or an organization a connection names as an " +
		"owner target; a repeated call creates a second project",
	Tags:     []string{"github", "projects", "create", "planning"},
	Risk:     changeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"title":` + titleSchema + `},` +
		`"required":["title"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(createdOutput),
	Arguments: []capability.Argument{
		{Name: "title", Description: "Project title, 1 to 256 characters", Required: true},
	},
	Fields: []capability.Field{createdField},
	Examples: []capability.Example{{
		Description: "Create a project of an organization",
		Arguments:   json.RawMessage(`{"owner":"orgs/octo-org","title":"Roadmap 2027"}`),
	}},
}

// createProject creates one empty project of the bound owner.
func (c *Client) createProject(ctx context.Context, title string) (*Created, error) {
	const op = "create project"
	if c.target.kind != kindOwner {
		return nil, providerError(op, "this client is not bound to an owner")
	}
	ownerID, err := c.ownerID(ctx, op, c.target)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Create *projectAnswerJSON `json:"create"`
	}
	if err := c.mutate(ctx, op, createProjectMutation, map[string]any{"owner": ownerID, "title": title},
		&answer); err != nil {
		return nil, err
	}
	state, err := stateOf(op, c.target, answer.Create)
	if err != nil {
		return nil, err
	}
	return &Created{Created: *state}, nil
}

func invokeProjectsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var arguments struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(raw, &arguments); err != nil {
		return nil, unreadable("create project")
	}
	owner, err := selectOwner(resolved, kindOwner, raw)
	if err != nil {
		return nil, err
	}
	if err := refuseNewProject(resolved, owner); err != nil {
		return nil, err
	}
	if err := checkProjectTitle(arguments.Title); err != nil {
		return nil, err
	}
	client, err := openAt(ctx, resolved, secrets, red, owner)
	if err != nil {
		return nil, err
	}
	return owner.locate(client.createProject(ctx, arguments.Title))
}

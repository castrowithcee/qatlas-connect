package github

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var draftsCreate = capability.Descriptor{
	ID:      Provider + ".project-drafts.create",
	Version: 1,
	Title:   "Create a GitHub project draft",
	Description: "Add one draft issue to a GitHub project a connection allows, then set field " +
		"values; a repeated call adds a second draft",
	Tags:     []string{"github", "projects", "drafts", "create", "planning"},
	Risk:     changeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"title":` + titleSchema + `,` +
		`"body":` + bodySchema + `,"fields":` + fieldsSchema + `},"required":["title"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(planningOutput),
	Arguments: []capability.Argument{
		{Name: "title", Description: "Draft title, 1 to 256 characters", Required: true},
		{Name: "body", Description: "Draft body in Markdown, at most 65536 characters"},
		{Name: "fields", Description: fieldsDescription},
	},
	Fields: issuePlanningFields,
	Examples: []capability.Example{{
		Description: "Note an idea as a draft",
		Arguments:   json.RawMessage(`{"title":"Evaluate a cache for reads","fields":{"Status":"Todo"}}`),
	}},
}

const draftMutation = `mutation($project:ID!,$title:String!,$body:String){add:addProjectV2DraftIssue(` +
	`input:{projectId:$project,title:$title,body:$body}){projectItem{id}}}`

// CreateDraft adds one draft issue to the bound project and then writes the given field values.
func (c *Client) CreateDraft(ctx context.Context, title string, body *string, values FieldValues) (*Planning, error) {
	const op = "create draft issue"
	if c.target.kind != kindProject {
		return nil, providerError(op, "this connection is not bound to a project")
	}
	if err := (IssueContent{Title: &title, Body: body}).check(true); err != nil {
		return nil, err
	}
	inputs, err := values.inputs()
	if err != nil {
		return nil, err
	}
	info, _, err := c.resolve(ctx, op, planningRequest{fields: len(inputs) > 0})
	if err != nil {
		return nil, err
	}
	changes, err := info.resolve(inputs)
	if err != nil {
		return nil, err
	}
	variables := map[string]any{"project": info.id, "title": title, "body": nil}
	if body != nil {
		variables["body"] = *body
	}
	var added struct {
		Add *struct {
			Item *struct {
				ID string `json:"id"`
			} `json:"projectItem"`
		} `json:"add"`
	}
	if err := c.mutate(ctx, op, draftMutation, variables, &added); err != nil {
		return nil, err
	}
	if added.Add == nil || added.Add.Item == nil || added.Add.Item.ID == "" {
		return nil, invalidResponse(op, true)
	}
	return c.finish(ctx, op, &Planning{ItemID: added.Add.Item.ID}, info.id, changes), nil
}

func invokeDraftsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var arguments struct {
		Title  string      `json:"title"`
		Body   *string     `json:"body"`
		Fields FieldValues `json:"fields"`
	}
	if err := json.Unmarshal(raw, &arguments); err != nil {
		return nil, unreadable("create draft issue")
	}
	bound, err := selectTarget(resolved, kindProject, raw)
	if err != nil {
		return nil, err
	}
	if err := (IssueContent{Title: &arguments.Title, Body: arguments.Body}).check(true); err != nil {
		return nil, err
	}
	if _, err := arguments.Fields.inputs(); err != nil {
		return nil, err
	}
	client, err := openAt(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	return bound.locate(client.CreateDraft(ctx, arguments.Title, arguments.Body, arguments.Fields))
}

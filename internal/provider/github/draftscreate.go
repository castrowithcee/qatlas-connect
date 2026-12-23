package github

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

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
		"values, optionally with assignees; a repeated call adds a second draft",
	Tags:     []string{"github", "projects", "drafts", "create", "planning"},
	Risk:     changeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"title":` + titleSchema + `,` +
		`"body":` + bodySchema + `,"assignees":` + assigneesSchema + `,"fields":` + fieldsSchema + `},` +
		`"required":["title"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(planningOutput),
	Arguments: []capability.Argument{
		{Name: "title", Description: "Draft title, 1 to 256 characters", Required: true},
		{Name: "body", Description: "Draft body in Markdown, at most 65536 characters"},
		{Name: "assignees", Description: "Assignee logins to set"},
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

// assignedDraftMutation also assigns users and reads back whom GitHub assigned.
const assignedDraftMutation = `mutation($project:ID!,$title:String!,$body:String,$assignees:[ID!])` +
	`{add:addProjectV2DraftIssue(input:{projectId:$project,title:$title,body:$body,assigneeIds:$assignees})` +
	`{projectItem{id content{... on DraftIssue{assignees(first:10){nodes{id}}}}}}}`

// CreateDraft adds one draft issue to the bound project, assigned to the named logins, and then writes the
// given field values.
func (c *Client) CreateDraft(ctx context.Context, title string, body *string, assignees []string,
	values FieldValues) (*Planning, error) {
	const op = "create draft issue"
	if c.target.kind != kindProject {
		return nil, providerError(op, "this connection is not bound to a project")
	}
	if err := (IssueContent{Title: &title, Body: body, Assignees: &assignees}).check(true); err != nil {
		return nil, err
	}
	inputs, err := values.inputs()
	if err != nil {
		return nil, err
	}
	info, nodes, err := c.resolve(ctx, op, planningRequest{fields: len(inputs) > 0, assignees: assignees})
	if err != nil {
		return nil, err
	}
	changes, err := info.resolve(inputs)
	if err != nil {
		return nil, err
	}
	itemID, missing, err := c.sendDraft(ctx, op, info.id, title, body, assignees, nodes.assignees)
	if err != nil {
		return nil, err
	}
	result := c.finish(ctx, op, &Planning{ItemID: itemID}, info.id, changes)
	if len(missing) > 0 {
		result.Complete = false
		result.Error = strings.TrimPrefix(result.Error+"; the draft was created, but GitHub did not assign "+
			strings.Join(missing, ", ")+"; set assignees with github.project-drafts.update", "; ")
	}
	return result, nil
}

// sendDraft sends the one create of a draft and names the assignees, given as logins and their nodes, that
// GitHub's answer does not show.
func (c *Client) sendDraft(ctx context.Context, op, projectID, title string, body *string,
	logins, ids []string) (string, []string, error) {
	variables := map[string]any{"project": projectID, "title": title, "body": nil}
	if body != nil {
		variables["body"] = *body
	}
	document := draftMutation
	if len(logins) > 0 {
		document, variables["assignees"] = assignedDraftMutation, ids
	}
	var added struct {
		Add *struct {
			Item *struct {
				ID      string `json:"id"`
				Content *struct {
					Assignees linkedNodesJSON `json:"assignees"`
				} `json:"content"`
			} `json:"projectItem"`
		} `json:"add"`
	}
	if err := c.mutate(ctx, op, document, variables, &added); err != nil {
		return "", nil, err
	}
	if added.Add == nil || added.Add.Item == nil || added.Add.Item.ID == "" {
		return "", nil, invalidResponse(op, true)
	}
	var assigned linkedNodesJSON
	if content := added.Add.Item.Content; content != nil {
		assigned = content.Assignees
	}
	var missing []string
	for i, id := range ids {
		if !assigned.holds(id) && !slices.Contains(missing, logins[i]) {
			missing = append(missing, logins[i])
		}
	}
	return added.Add.Item.ID, missing, nil
}

func invokeDraftsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var arguments struct {
		Title     string      `json:"title"`
		Body      *string     `json:"body"`
		Assignees []string    `json:"assignees"`
		Fields    FieldValues `json:"fields"`
	}
	if err := json.Unmarshal(raw, &arguments); err != nil {
		return nil, unreadable("create draft issue")
	}
	bound, err := selectTarget(resolved, kindProject, raw)
	if err != nil {
		return nil, err
	}
	if err := (IssueContent{Title: &arguments.Title, Body: arguments.Body,
		Assignees: &arguments.Assignees}).check(true); err != nil {
		return nil, err
	}
	if _, err := arguments.Fields.inputs(); err != nil {
		return nil, err
	}
	client, err := openAt(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	return bound.locate(client.CreateDraft(ctx, arguments.Title, arguments.Body, arguments.Assignees,
		arguments.Fields))
}

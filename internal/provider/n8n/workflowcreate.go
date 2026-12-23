package n8n

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var workflowsCreate = capability.Descriptor{
	ID:      Provider + ".workflows.create",
	Version: 3,
	Title:   "Create an n8n workflow",
	Description: "Create one workflow of the bound n8n instance from its name, nodes, connections, and " +
		"settings; a repeated call creates a second workflow. There is no tool to start the created workflow: " +
		"the Public API documents no endpoint for that",
	Tags:     []string{"n8n", "workflows", "create", "automation"},
	Risk:     n8nChangeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + workflowWriteInputProperties + `,` +
		`"project_id":` + targetIDSchema + `,` + workflowDetailProperties + `},` +
		`"required":["name","nodes","connections","settings"],` +
		`"additionalProperties":false}`),
	OutputSchema: json.RawMessage(workflowDetailSchema),
	Arguments: append(append(workflowWriteArguments("A parameter holding "+withheldPlaceholder+", or a node with "+
		"parameters_withheld true, is refused: a new workflow has no value to restore"),
		capability.Argument{Name: "project_id", Description: "Project to create the workflow in; required, " +
			"and must be inside this connection's project allow-list, when this connection restricts projects, " +
			"or excludes any; " +
			"otherwise optional, defaulting to the API key owner's personal project"},
	), workflowDetailArguments...),
	Fields: workflowDetailFields,
	Examples: []capability.Example{{
		Description: "Create a minimal manually-triggered workflow",
		Arguments: json.RawMessage(`{"name":"My workflow","nodes":[{"id":"1","name":"Manual Trigger",` +
			`"type":"n8n-nodes-base.manualTrigger"}],"connections":{},"settings":{}}`),
	}},
}

type workflowsCreateArguments struct {
	Name        string          `json:"name"`
	Nodes       []nodeInput     `json:"nodes"`
	Connections json.RawMessage `json:"connections"`
	Settings    settingsInput   `json:"settings"`
	ProjectID   string          `json:"project_id"`
	workflowDetails
}

func invokeWorkflowsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "create workflow"
	var input workflowsCreateArguments
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, providerError(op, "the validated arguments could not be read")
	}
	bound, err := boundScope(resolved)
	if err != nil {
		return nil, err
	}
	if len(bound.workflows) > 0 {
		return nil, invalidRequest("this connection restricts workflows by an allow-list, so it cannot " +
			"create one: a newly created workflow can never already be on that list")
	}
	switch {
	case len(bound.projects) > 0 && input.ProjectID == "":
		return nil, invalidRequest("this connection restricts projects, so workflows.create requires " +
			"project_id naming one of the allowed projects")
	case input.ProjectID != "":
		if err := selectProjectTarget(resolved, input.ProjectID); err != nil {
			return nil, err
		}
	}
	if err := bound.requireProjectID(input.ProjectID); err != nil {
		return nil, err
	}
	if err := refuseWithheldPlaceholders(input.Nodes); err != nil {
		return nil, err
	}
	body, err := workflowWriteBody(input.Name, input.Nodes, input.Connections, input.Settings)
	if err != nil {
		return nil, err
	}
	if input.ProjectID != "" {
		body["projectId"] = input.ProjectID
	}
	if err := input.addTo(body); err != nil {
		return nil, err
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.CreateWorkflow(ctx, body)
}

// CreateWorkflow sends the one changing POST /workflows request, then re-reads the workflow it created to
// answer with the same scope-checked detail workflows.get would, and to re-apply this connection's project
// allow-list to where n8n actually placed it, see (*Client).verifyPlacement.
func (c *Client) CreateWorkflow(ctx context.Context, body map[string]any) (*WorkflowDetail, error) {
	const op = "create workflow"
	var created struct {
		ID string `json:"id"`
	}
	if err := c.change(ctx, op, http.MethodPost, "/workflows", nil, body, &created, maxWorkflowWriteBytes); err != nil {
		return nil, err
	}
	if created.ID == "" {
		return nil, &provider.Error{Class: provider.ClassInvalidResponse, Op: op,
			Message: "n8n did not report the ID of the created workflow" + uncertain}
	}
	workflow, err := c.fetchWorkflow(ctx, op, created.ID)
	if err != nil {
		return nil, err
	}
	if err := c.verifyPlacement(op, workflow); err != nil {
		return nil, err
	}
	detail := detailOf(*workflow)
	return &detail, nil
}

package makeapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var scenariosCreate = capability.Descriptor{
	ID:      Provider + ".scenarios.create",
	Version: 1,
	Title:   "Create a Make scenario",
	Description: "Create one scenario in the bound team from a blueprint and a scheduling configuration; a " +
		"repeated call creates a second scenario, never replaces the first. Always creates in the " +
		"connection's own bound team, never a caller-named one, and is refused outright on a connection " +
		"restricted by a scenario allow-list, since a scenario that does not exist yet can never already be " +
		"on that list",
	Tags:     []string{"make", "scenarios", "create", "automation"},
	Risk:     makeChangeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` +
		`"blueprint":{"type":"object"},"scheduling":` + schedulingWriteSchema + `,` +
		`"folder_id":` + idSchema + `,"description":{"type":"string","maxLength":` +
		strconv.Itoa(maxDescriptionLength) + `},"confirm_new_app":{"type":"boolean"},` + scenarioOriginSchema + `},` +
		`"required":["blueprint","scheduling"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(scenarioSummarySchema),
	Arguments: append([]capability.Argument{
		{Name: "blueprint", Description: "The scenario's modules, their wiring, and their configuration, as " +
			"a JSON object; Make validates every module and any connection, key, or webhook reference itself", Required: true},
		{Name: "scheduling", Description: "Scheduling configuration, a JSON object with at least a \"type\" " +
			"field; further, type-specific fields are undocumented here and passed through unvalidated beyond " +
			"a size and nesting limit", Required: true},
		{Name: "folder_id", Description: "Folder to file the new scenario under, when this zone uses folders"},
		{Name: "description", Description: "Scenario description, up to " + strconv.Itoa(maxDescriptionLength) + " characters"},
		{Name: "confirm_new_app", Description: "Set true to confirm creating this scenario when its blueprint " +
			"uses an app for the first time in this organization; Make otherwise refuses the create"},
	}, scenarioOriginArguments...),
	Fields: scenarioSummaryFields,
	Examples: []capability.Example{{Description: "Create a minimal on-demand scenario",
		Arguments: json.RawMessage(`{"blueprint":{"name":"My scenario","flow":[]},"scheduling":{"type":"on-demand"}}`)},
		{Description: "Create a scenario that declares one input field",
			Arguments: json.RawMessage(`{"blueprint":{"name":"My scenario","flow":[]},"scheduling":{"type":"on-demand"},` +
				`"input_spec":[{"name":"customer","type":"text"}]}`)}},
}

type scenariosCreateArguments struct {
	Blueprint     json.RawMessage `json:"blueprint"`
	Scheduling    json.RawMessage `json:"scheduling"`
	FolderID      int64           `json:"folder_id"`
	Description   string          `json:"description"`
	ConfirmNewApp bool            `json:"confirm_new_app"`
	scenarioOrigin
}

func invokeScenariosCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "create scenario"
	var input scenariosCreateArguments
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, providerError(op, "the validated arguments could not be read")
	}
	bound, err := boundScope(resolved)
	if err != nil {
		return nil, err
	}
	if bound.restricted() {
		return nil, invalidRequest("this connection restricts scenarios by an allow-list, so it cannot " +
			"create one: a newly created scenario can never already be on that list")
	}
	if err := validJSONObject(input.Blueprint, maxBlueprintWriteBytes, maxBlueprintDepth, "blueprint"); err != nil {
		return nil, err
	}
	if err := refuseMaskedBlueprint(input.Blueprint); err != nil {
		return nil, err
	}
	if err := validJSONObject(input.Scheduling, maxSchedulingWriteBytes, maxSchedulingDepth, "scheduling"); err != nil {
		return nil, err
	}
	if err := input.scenarioOrigin.validate(); err != nil {
		return nil, err
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.CreateScenario(ctx, input)
}

// CreateScenario sends the one changing POST /scenarios request, teamId always the connection's own bound
// team, never a caller-supplied one, and blueprint and scheduling encoded to the JSON strings Make's own
// request body wants (see the package doc). Make's own create response already carries the full created
// scenario, unlike n8n's own createWorkflow, so this reads it directly instead of a second, separate GET, and
// re-applies the bound team and scenario allow-list to it before returning.
func (c *Client) CreateScenario(ctx context.Context, input scenariosCreateArguments) (*ScenarioSummary, error) {
	const op = "create scenario"
	if excluded, err := c.inExcludedFolder(ctx, op, input.FolderID); err != nil {
		return nil, err
	} else if excluded {
		return nil, invalidRequest("folder_id is outside the targets of this connection")
	}
	if err := c.verifyTemplate(ctx, op, input.TemplateID); err != nil {
		return nil, err
	}
	body := map[string]any{
		"teamId":     c.scope.teamID,
		"blueprint":  string(input.Blueprint),
		"scheduling": string(input.Scheduling),
	}
	if input.FolderID > 0 {
		body["folderId"] = input.FolderID
	}
	if input.Description != "" {
		body["description"] = input.Description
	}
	input.scenarioOrigin.addTo(body)
	var query url.Values
	if input.ConfirmNewApp {
		query = url.Values{"confirmed": {"true"}}
	}
	var wrapper struct {
		Scenario scenarioJSON `json:"scenario"`
	}
	if err := c.change(ctx, op, http.MethodPost, "/scenarios", query, body, &wrapper, needWrite, uncertain); err != nil {
		return nil, err
	}
	if wrapper.Scenario.ID == 0 {
		return nil, &provider.Error{Class: provider.ClassInvalidResponse, Op: op,
			Message: "Make did not report the created scenario" + uncertain}
	}
	if err := c.verifyScopeAfterChange(ctx, op, &wrapper.Scenario); err != nil {
		return nil, err
	}
	summary := summaryOf(wrapper.Scenario)
	return &summary, nil
}

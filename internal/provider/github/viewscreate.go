package github

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

var viewsCreate = capability.Descriptor{
	ID:      Provider + ".project-views.create",
	Version: 1,
	Title:   "Create a GitHub project view",
	Description: "Create one table, board, or roadmap view with its visible fields and filter in a GitHub " +
		"project a connection allows; a repeated call creates a second view",
	Tags:     []string{"github", "projects", "views", "create", "planning"},
	Risk:     changeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"name":` + fieldNameSchema + `,` +
		`"layout":` + layoutSchema + `,"fields":` + visibleFieldsSchema + `,"filter":` + viewFilterSchema + `},` +
		`"required":["name","layout"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"view":` + viewOutput + `,` +
		`"complete":{"type":"boolean"},"error":{"type":"string"}},"required":["view","complete"],` +
		`"additionalProperties":false}`),
	Arguments: []capability.Argument{
		{Name: "name", Description: "Name of the new view, 1 to 100 characters", Required: true},
		{Name: "layout", Description: "table, board, or roadmap", Required: true},
		{Name: "fields", Description: "Names of the fields the view shows, in their order, compared without " +
			"case; GitHub shows the title first in every view; GitHub's default selection when omitted, and " +
			"refused for a roadmap"},
		{Name: "filter", Description: "Filter of the view in GitHub's project filter syntax, such as " +
			"status:Todo label:bug, at most 512 characters; set by a second change after the create"},
	},
	Fields: []capability.Field{changedView,
		{Name: "complete", Description: "False when the view was created but its filter could not be set"},
		{Name: "error", Description: "Why the filter was not set, or may not have been; the view exists either way"}},
	Examples: []capability.Example{{
		Description: "Create a board of the open bugs",
		Arguments: json.RawMessage(`{"name":"Bugs","layout":"board","fields":["Assignees","Priority"],` +
			`"filter":"label:bug -status:Done"}`),
	}},
}

// ViewSpec is a new view; nil fields take GitHub's default selection.
type ViewSpec struct {
	Name   string    `json:"name"`
	Layout string    `json:"layout"`
	Fields *[]string `json:"fields"`
	Filter *string   `json:"filter"`
}

func (spec ViewSpec) check() error {
	if err := checkName("name", spec.Name); err != nil {
		return err
	}
	if err := checkLayout(spec.Layout); err != nil {
		return err
	}
	if spec.Filter != nil {
		if err := checkFilter(*spec.Filter); err != nil {
			return err
		}
	}
	return checkVisibleFields(spec.Layout, spec.Fields)
}

// CreatedView is the answer of a view create. Once the view exists it is reported, so a caller never creates
// it a second time to learn the outcome; Complete is false when its filter could not be set.
type CreatedView struct {
	View     ProjectView `json:"view"`
	Complete bool        `json:"complete"`
	Error    string      `json:"error,omitempty"`
}

// CreateView creates one view in the bound project. GitHub takes no filter with a new view, so a filter is
// set by a second change; once the view exists, the answer reports it whatever that change's outcome.
func (c *Client) CreateView(ctx context.Context, spec ViewSpec) (*CreatedView, error) {
	const op = "create project view"
	if c.target.kind != kindProject {
		return nil, providerError(op, "this connection is not bound to a project")
	}
	if err := spec.check(); err != nil {
		return nil, err
	}
	info, _, err := c.resolve(ctx, op, planningRequest{fields: spec.Fields != nil})
	if err != nil {
		return nil, err
	}
	variables := map[string]any{"project": info.id, "name": spec.Name, "layout": viewLayouts[spec.Layout],
		"configuration": nil}
	if spec.Fields != nil {
		ids, err := info.visibleFields(*spec.Fields)
		if err != nil {
			return nil, err
		}
		variables["configuration"] = map[string]any{"visibleFieldIds": ids}
	}
	var answer viewAnswerJSON
	if err := c.mutate(ctx, op, createViewMutation, variables, &answer); err != nil {
		return nil, err
	}
	created, err := answer.changed(op, "")
	if err != nil {
		return nil, err
	}
	result := &CreatedView{View: created.schema(), Complete: true}
	if spec.Filter == nil || *spec.Filter == "" {
		return result, nil
	}
	filtered, err := c.updateView(ctx, op, created.ID, map[string]any{"filter": *spec.Filter})
	if err != nil {
		result.Complete, result.Error = false, "the view was created, but its filter was not set: "+messageOf(err)
		return result, nil
	}
	result.View = filtered.schema()
	return result, nil
}

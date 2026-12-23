package makeapi

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// The limits of the interface and template arguments of scenarios.create. Make documents none, so all are local
// ceilings, far above a realistic scenario interface.
const (
	maxInterfaceFields    = 200
	maxInterfaceBytes     = 64 << 10
	maxInterfaceDepth     = 16
	needScenarioTemplates = "the templates:read scope, which reading the template of template_id needs"
)

// scenarioOriginSchema holds the schema properties of scenarioOrigin. The items stay open objects: Make documents
// no members for them.
var scenarioOriginSchema = `"template_id":` + idSchema + `,` +
	`"input_spec":{"type":"array","maxItems":` + strconv.Itoa(maxInterfaceFields) + `,"items":{"type":"object"}},` +
	`"output_spec":{"type":"array","maxItems":` + strconv.Itoa(maxInterfaceFields) + `,"items":{"type":"object"}},` +
	`"template_metadata":{"type":"object"}`

var scenarioOriginArguments = []capability.Argument{
	{Name: "template_id", Description: "Template the scenario is based on, of the bound team or public; only " +
		"links it, the blueprint is still required"},
	{Name: "input_spec", Description: "Input interface of the scenario, one JSON object per input field"},
	{Name: "output_spec", Description: "Output interface of the scenario, one JSON object per output field"},
	{Name: "template_metadata", Description: "Metadata linking the scenario to its template, as a JSON object"},
}

// scenarioOrigin is the template and the interface a new scenario declares.
type scenarioOrigin struct {
	TemplateID       int64           `json:"template_id"`
	InputSpec        json.RawMessage `json:"input_spec"`
	OutputSpec       json.RawMessage `json:"output_spec"`
	TemplateMetadata json.RawMessage `json:"template_metadata"`
}

// metadata returns the members of Make's own metadata object the caller gave, by their name there.
func (o scenarioOrigin) metadata() map[string]json.RawMessage {
	given := map[string]json.RawMessage{}
	for name, value := range map[string]json.RawMessage{"input_spec": o.InputSpec, "output_spec": o.OutputSpec,
		"template_metadata": o.TemplateMetadata} {
		if len(value) > 0 {
			given[name] = value
		}
	}
	return given
}

func (o scenarioOrigin) validate() error {
	for name, value := range o.metadata() {
		if err := validJSONObject(value, maxInterfaceBytes, maxInterfaceDepth, name); err != nil {
			return err
		}
	}
	return nil
}

// addTo sets the request members of the given arguments and none for the others.
func (o scenarioOrigin) addTo(body map[string]any) {
	if o.TemplateID > 0 {
		body["basedon"] = o.TemplateID
	}
	if metadata := o.metadata(); len(metadata) > 0 {
		body["metadata"] = metadata
	}
}

// verifyTemplate proves that a named template belongs to the bound team or is public, since the token may read
// templates of other teams too.
func (c *Client) verifyTemplate(ctx context.Context, op string, templateID int64) error {
	if templateID == 0 {
		return nil
	}
	var wrapper struct {
		Template struct {
			ID     int64 `json:"id"`
			TeamID int64 `json:"teamId"`
			Public bool  `json:"public"`
		} `json:"template"`
	}
	if err := c.get(ctx, op, "/templates/"+strconv.FormatInt(templateID, 10),
		url.Values{"cols[]": {"id", "teamId", "public"}}, &wrapper, needScenarioTemplates); err != nil {
		return err
	}
	template := wrapper.Template
	if template.ID != templateID {
		return invalidResponse(op, "Make did not report the requested template")
	}
	if template.TeamID != c.scope.teamID && !template.Public {
		return invalidRequest("template_id is outside the targets of this connection")
	}
	return nil
}

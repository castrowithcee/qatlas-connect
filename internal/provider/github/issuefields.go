package github

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// github.issue-fields.list reads the issue fields of a repository, an organization, or a user account
// (issuefieldslist.go); github.issue-fields.create and update manage the fields themselves
// (issuefieldsmanage.go). github.issue-fields.set writes one or more field values
// of an issue of a repository a connection allows, by the field and option identifiers
// github.issue-fields.list reports; GitHub applies every value of one call as a single mutation, so it either
// applies as a whole or not at all.
//
// Verified 2026-09-29 against GitHub's public GraphQL reference schema
// (https://docs.github.com/public/fpt/schema.docs.graphql): Repository.issueFields and
// Organization.issueFields (an IssueFieldsConnection of IssueFieldText, IssueFieldNumber, IssueFieldDate,
// IssueFieldSingleSelect, and IssueFieldMultiSelect) and the setIssueFieldValue mutation
// (IssueFieldCreateOrUpdateInput with fieldId and exactly one of textValue, numberValue, dateValue,
// singleSelectOptionId, multiSelectOptionIds, or delete) carry no @preview marker in this schema, the same
// stability signal github.sub-issues.* and github.issue-dependencies.* were verified by in the first
// milestone; they are not reachable from docs.github.com/en/graphql/reference's rendered pages yet, so this
// is stated on the schema alone. IssueFieldCreateOrUpdateInput also carries confidence, rationale, and
// suggest properties the official github/github-mcp-server (MIT) exposes only behind its own
// update_issue_suggestions GraphQL feature-flag context, an agent-suggestion workflow of that server's own,
// not a capability GitHub documents as generally available; Qatlas does not send them.

const (
	fieldIDSchema  = `{"type":"string","minLength":1,"maxLength":200,"pattern":"` + nodeIDPattern + `"}`
	dateOnlySchema = `{"type":"string","pattern":"^[0-9]{4}-[0-9]{2}-[0-9]{2}$"}`
)

const issueFieldsChangePermission = "GitHub refused this change of the issue field values of this issue; it " +
	"needs repo on a classic token, or Issues: read and write on a fine-grained token"

const issueFieldValueSchema = `{"type":"object","properties":{"field_id":` + fieldIDSchema + `,` +
	`"text_value":{"type":"string","maxLength":65536},"number_value":{"type":"number"},` +
	`"date_value":` + dateOnlySchema + `,"single_select_option_id":` + fieldIDSchema + `,` +
	`"multi_select_option_ids":{"type":"array","maxItems":50,"items":` + fieldIDSchema + `},` +
	`"delete":{"type":"boolean"}},"required":["field_id"],"additionalProperties":false}`
const issueFieldValuesSchema = `{"type":"array","minItems":1,"maxItems":20,"items":` + issueFieldValueSchema + `}`

var issueFieldsSet = capability.Descriptor{
	ID:      Provider + ".issue-fields.set",
	Version: 1,
	Title:   "Set GitHub issue field values",
	Description: "Set or clear text, number, date, single-select, and multi-select issue field " +
		"values on one issue of a repository a connection allows, by field and option identifier, " +
		"as github.issue-fields.list reports them; GitHub applies every value of one call as a single mutation",
	Tags:        []string{"github", "issues", "issuefields", "set"},
	Risk:        changeRisk(capability.EffectUpdate, capability.IdempotencyIdempotent),
	Provider:    Provider,
	InputSchema: inputSchema(`"number":`+numberSchema+`,"fields":`+issueFieldValuesSchema, "number", "fields"),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"number":{"type":"integer"},` +
		`"url":{"type":"string"},"updated":{"type":"integer"}},` +
		`"required":["number","updated"],"additionalProperties":false}`),
	Arguments: []capability.Argument{
		{Name: "number", Description: "Issue number in the repository", Required: true},
		{Name: "fields", Description: "Field values to set, each with field_id as github.issue-fields.list " +
			"reports it, and exactly one of text_value, number_value, date_value (YYYY-MM-DD), " +
			"single_select_option_id, multi_select_option_ids ([] clears a multi-select field), or delete: " +
			"true to remove the value; at most 20", Required: true},
	},
	Fields: []capability.Field{
		{Name: "url", Description: "Web address of the issue"},
		{Name: "updated", Description: "Count of field values sent, which GitHub applied as a whole"},
		{Name: "number", Description: "Issue number the field values were set on"},
	},
	Examples: []capability.Example{{
		Description: "Set a text field and clear a select field",
		Arguments: json.RawMessage(`{"number":42,"fields":[` +
			`{"field_id":"IF_kwDOAxxxx","text_value":"Backend"},{"field_id":"IF_kwDOAyyyy","delete":true}]}`),
	}},
}

// issueFieldValueArgument is one entry of github.issue-fields.set's own fields argument.
type issueFieldValueArgument struct {
	FieldID              string   `json:"field_id"`
	TextValue            *string  `json:"text_value"`
	NumberValue          *float64 `json:"number_value"`
	DateValue            *string  `json:"date_value"`
	SingleSelectOptionID *string  `json:"single_select_option_id"`
	MultiSelectOptionIDs []string `json:"multi_select_option_ids"`
	Delete               *bool    `json:"delete"`
}

// check applies the bound every field value of github.issue-fields.set shares: exactly one value or delete.
func (f issueFieldValueArgument) check() error {
	if strings.TrimSpace(f.FieldID) == "" {
		return invalidRequest("fields.field_id is required")
	}
	count := 0
	if f.TextValue != nil {
		count++
	}
	if f.NumberValue != nil {
		count++
	}
	if f.DateValue != nil {
		count++
	}
	if f.SingleSelectOptionID != nil {
		count++
	}
	if f.MultiSelectOptionIDs != nil {
		count++
	}
	if f.Delete != nil && *f.Delete {
		count++
	}
	if count != 1 {
		return invalidRequest("each field needs exactly one of text_value, number_value, date_value, " +
			"single_select_option_id, multi_select_option_ids, or delete: true")
	}
	return nil
}

// mutationInput builds the GraphQL IssueFieldCreateOrUpdateInput of one field value.
func (f issueFieldValueArgument) mutationInput() map[string]any {
	input := map[string]any{"fieldId": f.FieldID}
	switch {
	case f.TextValue != nil:
		input["textValue"] = *f.TextValue
	case f.NumberValue != nil:
		input["numberValue"] = *f.NumberValue
	case f.DateValue != nil:
		input["dateValue"] = *f.DateValue
	case f.SingleSelectOptionID != nil:
		input["singleSelectOptionId"] = *f.SingleSelectOptionID
	case f.MultiSelectOptionIDs != nil:
		input["multiSelectOptionIds"] = f.MultiSelectOptionIDs
	case f.Delete != nil && *f.Delete:
		input["delete"] = true
	}
	return input
}

const setIssueFieldValueMutation = `mutation($issueId:ID!,$fields:[IssueFieldCreateOrUpdateInput!]!){` +
	`setIssueFieldValue(input:{issueId:$issueId,issueFields:$fields}){issue{id url}}}`

// IssueFieldsChange confirms one github.issue-fields.set call.
type IssueFieldsChange struct {
	Number  int    `json:"number"`
	URL     string `json:"url,omitempty"`
	Updated int    `json:"updated"`
}

// setIssueFields sends every field value of one call as a single GraphQL mutation, which GitHub applies as a
// whole: a failure changes nothing this call sent.
func (c *Client) setIssueFields(ctx context.Context, number int, values []issueFieldValueArgument) (*IssueFieldsChange, error) {
	const op = "set issue fields"
	nodeID, err := c.issueNodeID(ctx, op, number)
	if err != nil {
		return nil, actionsFailure(err, issueFieldsChangePermission)
	}
	inputs := make([]map[string]any, len(values))
	for i, value := range values {
		inputs[i] = value.mutationInput()
	}
	var answer struct {
		SetIssueFieldValue struct {
			Issue struct {
				ID  string `json:"id"`
				URL string `json:"url"`
			} `json:"issue"`
		} `json:"setIssueFieldValue"`
	}
	variables := map[string]any{"issueId": nodeID, "fields": inputs}
	if err := c.mutate(ctx, op, setIssueFieldValueMutation, variables, &answer); err != nil {
		return nil, actionsFailure(err, issueFieldsChangePermission)
	}
	return &IssueFieldsChange{Number: number, URL: answer.SetIssueFieldValue.Issue.URL, Updated: len(values)}, nil
}

func invokeIssueFieldsSet(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var arguments struct {
		Number int                       `json:"number"`
		Fields []issueFieldValueArgument `json:"fields"`
	}
	if err := json.Unmarshal(raw, &arguments); err != nil {
		return nil, unreadable("set issue fields")
	}
	bound, err := selectTarget(resolved, kindRepository, raw)
	if err != nil {
		return nil, err
	}
	if err := checkNumber(arguments.Number); err != nil {
		return nil, err
	}
	if len(arguments.Fields) == 0 {
		return nil, invalidRequest("fields must name at least one field value")
	}
	for _, value := range arguments.Fields {
		if err := value.check(); err != nil {
			return nil, err
		}
	}
	client, err := openAt(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	return bound.locate(client.setIssueFields(ctx, arguments.Number, arguments.Fields))
}

func issueFieldsOperations() []capability.Operation {
	return []capability.Operation{
		{Descriptor: issueFieldsList, Handler: capability.Handler(invokeIssueFieldsList)},
		{Descriptor: issueFieldsSet, Handler: capability.Handler(invokeIssueFieldsSet)},
		{Descriptor: issueFieldsCreate, Handler: capability.Handler(invokeIssueFieldsCreate)},
		{Descriptor: issueFieldsUpdate, Handler: capability.Handler(invokeIssueFieldsUpdate)},
	}
}

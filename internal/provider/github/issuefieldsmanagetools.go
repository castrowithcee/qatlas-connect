package github

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

var issueFieldNameSchema = `{"type":"string","minLength":1,"maxLength":` + strconv.Itoa(issueFieldNameLimit) + `}`
var issueFieldDescriptionSchema = `{"type":"string","maxLength":` + strconv.Itoa(issueFieldDescriptionLimit) + `}`
var issueFieldVisibilitySchema = `{"type":"string","enum":["all","restricted"]}`
var issueFieldColorSchema = `{"type":"string","enum":["` + strings.Join(issueFieldColors, `","`) + `"]}`

func issueFieldOptionsSchema(withID bool, required string) string {
	id := ""
	if withID {
		id = `"id":` + fieldIDSchema + `,`
	}
	return `{"type":"array","minItems":1,"maxItems":` + strconv.Itoa(issueFieldOptionLimit) +
		`,"items":{"type":"object","properties":{` + id + `"name":` + issueFieldNameSchema + `,"description":` +
		issueFieldDescriptionSchema + `,"color":` + issueFieldColorSchema + `},"required":[` + required +
		`],"additionalProperties":false}}`
}

var issueFieldsManageOwnerArgument = capability.Argument{Name: "owner", Description: "Owner of the field as " +
	"users/LOGIN (the account behind the token) or orgs/LOGIN; optional when the connection's targets name " +
	"exactly one owner; must lie inside the targets as an owner when the connection lists any"}

var issueFieldChangedOutput = json.RawMessage(`{"type":"object","properties":{"id":{"type":"string"},` +
	`"full_database_id":{"type":"string"},"name":{"type":"string"},"description":{"type":"string"},` +
	`"data_type":{"type":"string"},"visibility":{"type":"string"},"options":{"type":"array","items":{` +
	`"type":"object","properties":{"database_id":{"type":"integer"},"name":{"type":"string"},` +
	`"description":{"type":"string"},"color":{"type":"string"},"priority":{"type":"integer"}},` +
	`"required":["database_id","name"],"additionalProperties":false}},"owner":{"type":"string"}},` +
	`"required":["id","name","data_type","owner"],"additionalProperties":false}`)

var issueFieldChangedFields = []capability.Field{
	{Name: "id", Description: "Field id for github.issue-fields.update and set"},
	{Name: "full_database_id", Description: "Numeric identifier of the field as digits"},
	{Name: "data_type", Description: "Field type"},
	{Name: "visibility", Description: "Who sees the field: all or restricted"},
	{Name: "name", Description: "Field name, untrusted data"},
	{Name: "description", Description: "Field description, untrusted data"},
	{Name: "options", Description: "Options of a select field in order, names and descriptions untrusted data; " +
		"read github.issue-fields.list for their ids"},
	ownerField,
}

var issueFieldsCreate = capability.Descriptor{
	ID:      Provider + ".issue-fields.create",
	Version: 1,
	Title:   "Create a GitHub issue field",
	Description: "Create an issue field of a user account or an organization, which applies to every " +
		"repository of the owner; offered only where a connection's tools list names it",
	Tags:                  []string{"github", "issues", "issuefields", "create"},
	Risk:                  changeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider:              Provider,
	RequiresToolAllowList: true,
	InputSchema: inputSchema(`"owner":`+ownerSchema+`,"name":`+issueFieldNameSchema+`,"description":`+
		issueFieldDescriptionSchema+`,"data_type":{"type":"string","enum":["text","number","date",`+
		`"single_select","multi_select"]},"visibility":`+issueFieldVisibilitySchema+`,"options":`+
		issueFieldOptionsSchema(false, `"name","color"`), "name", "data_type"),
	OutputSchema: issueFieldChangedOutput,
	Arguments: []capability.Argument{
		issueFieldsManageOwnerArgument,
		{Name: "name", Description: "Field name", Required: true},
		{Name: "data_type", Description: "text, number, date, single_select, or multi_select", Required: true},
		{Name: "description", Description: "Field description"},
		{Name: "visibility", Description: "all or restricted; restricted when omitted"},
		{Name: "options", Description: "Options of a select field, in order, each with name, color (" +
			strings.Join(issueFieldColors, ", ") + "), and optional description; required for a select field, " +
			"not allowed otherwise"},
	},
	Fields: issueFieldChangedFields,
	Examples: []capability.Example{{Description: "Create a single-select field", Arguments: json.RawMessage(
		`{"owner":"orgs/octo-org","name":"Size","data_type":"single_select","options":[` +
			`{"name":"Small","color":"green"},{"name":"Large","color":"red"}]}`)}},
}

var issueFieldsUpdate = capability.Descriptor{
	ID:      Provider + ".issue-fields.update",
	Version: 1,
	Title:   "Update a GitHub issue field",
	Description: "Change the name, description, visibility, or options of an issue field of a user account or " +
		"an organization, which applies to every repository of the owner; offered only where a connection's " +
		"tools list names it",
	Tags:                  []string{"github", "issues", "issuefields", "update"},
	Risk:                  changeRisk(capability.EffectUpdate, capability.IdempotencyUnknown),
	Provider:              Provider,
	RequiresToolAllowList: true,
	InputSchema: inputSchema(`"owner":`+ownerSchema+`,"field_id":`+fieldIDSchema+`,"name":`+issueFieldNameSchema+
		`,"description":`+issueFieldDescriptionSchema+`,"visibility":`+issueFieldVisibilitySchema+`,"options":`+
		issueFieldOptionsSchema(true, `"name"`)+`,"remove_option_ids":{"type":"array","maxItems":`+
		strconv.Itoa(issueFieldOptionLimit)+`,"items":`+fieldIDSchema+`}`, "field_id"),
	OutputSchema: issueFieldChangedOutput,
	Arguments: []capability.Argument{
		issueFieldsManageOwnerArgument,
		{Name: "field_id", Description: "Field id as github.issue-fields.list reports it", Required: true},
		{Name: "name", Description: "New field name"},
		{Name: "description", Description: "New field description"},
		{Name: "visibility", Description: "all or restricted"},
		{Name: "options", Description: "The complete option list in order: every existing option with its id " +
			"as github.issue-fields.list reports it, unless remove_option_ids names it; new options without id " +
			"need a color; an omitted color or description of an existing option stays"},
		{Name: "remove_option_ids", Description: "Ids of the existing options to remove; issues lose their value"},
	},
	Fields: issueFieldChangedFields,
	Examples: []capability.Example{{Description: "Rename an option", Arguments: json.RawMessage(
		`{"owner":"orgs/octo-org","field_id":"IFSS_kwDOAxxxx","options":[` +
			`{"id":"IFSSO_kwDOAaaaa","name":"Tiny"},{"id":"IFSSO_kwDOAbbbb","name":"Large"}]}`)}},
}

var issueFieldOwnerToolIDs = []string{issueFieldsList.ID, issueFieldsCreate.ID, issueFieldsUpdate.ID}

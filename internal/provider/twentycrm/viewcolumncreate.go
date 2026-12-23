package twentycrm

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var viewColumnOptionSchema = `"aggregate_operation":` + enumSchema(chartAggregateOperations) +
	`,"label":` + metaLabelSchema + `,"view_field_group_id":` + uuidSchema + `,"conditional_availability":` +
	conditionalRuleSchema

// viewColumnVersioned are the members of a new column that need a minimum Twenty version.
var viewColumnVersioned = map[string]string{"label": "label", "conditionalAvailability": "conditional_availability"}

// checkColumnGroup refuses a column group that is not a live group of the view.
func checkColumnGroup(op string, view *changeableView, id *string) error {
	if id == nil {
		return nil
	}
	items, err := children(op, view.record.ViewFieldGroups)
	if err != nil {
		return err
	}
	for _, item := range items {
		var group struct {
			ID        string  `json:"id"`
			DeletedAt *string `json:"deletedAt"`
		}
		if json.Unmarshal(item, &group) == nil && group.DeletedAt == nil && equalUUID(group.ID, *id) {
			return nil
		}
	}
	return invalidRequest("view_field_group_id is not a column group of this view")
}

var viewfieldsCreate = capability.Descriptor{
	ID: Provider + ".view-fields.create", Version: 1, Title: "Add a column to a Twenty CRM view",
	Description: "Add one field as a column to a view of the Twenty workspace of a connection. The field must belong " +
		"to the object of the view, be active, and not be a system field, and must not be a column of the view yet. " +
		"The new column is visible unless is_visible is false. " + viewPartWriteNote + "." + ignoredNote,
	Tags:     []string{"twentycrm", "views", "columns", "create"},
	Risk:     viewWriteRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider, RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"view_id":` + uuidSchema + `,"field_id":` + uuidSchema +
		`,"is_visible":{"type":"boolean"},"size":` + viewColumnSizeSchema + `,"position":` + viewColumnPositionSchema +
		`,` + viewColumnOptionSchema + `},"required":["view_id","field_id"],"additionalProperties":false}`),
	OutputSchema: withIgnored(viewColumnSchema),
	Arguments: []capability.Argument{
		{Name: "view_id", Required: true, Description: "UUID of the view, as returned by twenty-crm.views.list"},
		{Name: "field_id", Required: true, Description: "UUID of the field, as returned by twenty-crm.meta-objects.get"},
		{Name: "is_visible", Description: "Whether the column is shown; true when omitted"},
		{Name: "size", Description: "Width of the column, an integer from 1 through 2000"},
		{Name: "position", Description: "Position among the columns, a number from 0 through 1000000"},
		{Name: "aggregate_operation", Description: "Aggregate in the summary row of the column, one of " +
			strings.Join(chartAggregateOperations, ", ")},
		{Name: "label", Description: "Own column heading, at most 100 characters. Needs Twenty v2.63 or newer"},
		{Name: "view_field_group_id", Description: "UUID of a column group of the view, as returned by " +
			"twenty-crm.views.get"},
		{Name: "conditional_availability", Description: "Visibility rule of the column, " + conditionalRuleForm +
			". Needs Twenty v2.71 or newer"},
	},
	Fields: append(append([]capability.Field{}, viewColumnFields...), ignoredField),
	Examples: []capability.Example{{Description: "Add a hidden column",
		Arguments: json.RawMessage(`{"view_id":"123e4567-e89b-42d3-a456-426614174000",` +
			`"field_id":"123e4567-e89b-42d3-a456-426614174001","is_visible":false}`)}},
}

// viewColumnCreate is the whole body of a column create.
type viewColumnCreate struct {
	ViewID          string   `json:"viewId"`
	FieldMetadataID string   `json:"fieldMetadataId"`
	IsVisible       *bool    `json:"isVisible,omitempty"`
	Size            *int     `json:"size,omitempty"`
	Position        *float64 `json:"position,omitempty"`

	AggregateOperation      *string         `json:"aggregateOperation,omitempty"`
	Label                   *string         `json:"label,omitempty"`
	ViewFieldGroupID        *string         `json:"viewFieldGroupId,omitempty"`
	ConditionalAvailability json.RawMessage `json:"conditionalAvailability,omitempty"`
}

// CreateViewColumn reads the view and its object, then sends exactly one POST.
func (c *Client) CreateViewColumn(ctx context.Context, body viewColumnCreate) (*ViewColumn, error) {
	const op = "add view column"
	view, err := c.fetchChangeableView(ctx, op, body.ViewID, viewStatusTexts)
	if err != nil {
		return nil, err
	}
	object, err := c.GetMetaObject(ctx, view.record.ObjectMetadataID)
	if err != nil {
		return nil, err
	}
	fieldName, usable := "", false
	for _, field := range object.Fields {
		if equalUUID(field.ID, body.FieldMetadataID) {
			fieldName, usable = field.Name, isTrue(field.IsActive) && !isTrue(field.IsSystem)
		}
	}
	if !usable {
		return nil, invalidRequest("the field is not an active, non-system field of the object of this view")
	}
	existing, found, err := view.columnOf(op, body.FieldMetadataID)
	if err != nil {
		return nil, err
	}
	if found {
		return nil, invalidRequest("this field is already a column of the view (column " + existing +
			"); change it with twenty-crm.view-fields.update")
	}
	if err := checkColumnGroup(op, view, body.ViewFieldGroupID); err != nil {
		return nil, err
	}
	var answer json.RawMessage
	if err := c.changeWith(ctx, op, viewColumnUncertain, http.MethodPost, viewFieldsPath, body, &answer); err != nil {
		return nil, mapViewWritePermission(err)
	}
	column, err := parseColumn(op, answer, "", body.ViewID, body.FieldMetadataID)
	if err != nil {
		return nil, uncertainly(err, viewColumnUncertain)
	}
	column.Field = metaText(&fieldName, metaNameMax)
	column.Ignored = ignoredArguments(body, answer, viewColumnVersioned)
	return column, nil
}

func invokeViewFieldsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	if err := requireWorkspaceScope(resolved); err != nil {
		return nil, err
	}
	body, err := newViewColumnCreate(raw)
	if err != nil {
		return nil, err
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.CreateViewColumn(ctx, body)
}

// newViewColumnCreate checks every argument and builds the request.
func newViewColumnCreate(raw json.RawMessage) (viewColumnCreate, error) {
	var none viewColumnCreate
	var args struct {
		ViewID    string   `json:"view_id"`
		FieldID   string   `json:"field_id"`
		IsVisible *bool    `json:"is_visible"`
		Size      *int     `json:"size"`
		Position  *float64 `json:"position"`

		Aggregate *string         `json:"aggregate_operation"`
		Label     *string         `json:"label"`
		GroupID   *string         `json:"view_field_group_id"`
		Rule      json.RawMessage `json:"conditional_availability"`
	}
	if json.Unmarshal(raw, &args) != nil {
		return none, providerError("add view column", "the validated arguments could not be read")
	}
	if !validUUID(args.ViewID) || !validUUID(args.FieldID) {
		return none, invalidRequest("view_id and field_id must be UUIDs")
	}
	if !validColumnShape(args.Size, args.Position) {
		return none, invalidRequest(errViewColumnInput)
	}
	if (args.Aggregate != nil && !contains(chartAggregateOperations, *args.Aggregate)) ||
		(args.Label != nil && !validMetaLabel(args.Label)) || !absentOrUUID(args.GroupID) {
		return none, invalidRequest("aggregate_operation must be a known aggregate, label 1 through 100 characters " +
			"without control characters, and view_field_group_id a UUID")
	}
	if args.Rule != nil && !validConditionalRule(args.Rule) {
		return none, invalidRequest(errConditionalRule)
	}
	body := viewColumnCreate{ViewID: strings.ToLower(args.ViewID), FieldMetadataID: strings.ToLower(args.FieldID),
		IsVisible: args.IsVisible, Size: args.Size, Position: args.Position, AggregateOperation: args.Aggregate,
		Label: args.Label, ConditionalAvailability: args.Rule}
	if args.GroupID != nil {
		group := strings.ToLower(*args.GroupID)
		body.ViewFieldGroupID = &group
	}
	return body, nil
}

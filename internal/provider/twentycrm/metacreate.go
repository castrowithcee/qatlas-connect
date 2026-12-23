package twentycrm

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// metaJSONMax bounds one free value of a new field.
const metaJSONMax = 10000

var (
	metaObjectOptionSchema = `"icon":` + viewIconSchema + `,"color":` + enumSchema(metaTagColors) + `,"shortcut":` +
		metaLabelSchema + `,"skip_name_field":{"type":"boolean"},"is_label_synced_with_name":{"type":"boolean"}`

	metaFieldOptionSchema = `"icon":` + viewIconSchema + `,"default_value":{},"settings":{"type":"object"},` +
		`"is_unique":{"type":"boolean"},"is_searchable":{"type":"boolean"},` +
		`"is_label_synced_with_name":{"type":"boolean"},"is_audit_logged":{"type":"boolean"}`

	metaIconArgument = capability.Argument{Name: "icon", Description: "Icon name such as IconList, matching " +
		viewIconPattern}
	metaLabelSyncArgument = capability.Argument{Name: "is_label_synced_with_name",
		Description: "Whether the label follows the API name"}
)

// metaFieldVersioned are the members of a new field that need a minimum Twenty version.
var metaFieldVersioned = map[string]string{"isSearchable": "is_searchable", "isAuditLogged": "is_audit_logged"}

// createdMetaField is the answer of meta-fields.create.
type createdMetaField struct {
	*MetaField
	Ignored []string `json:"ignored,omitempty"`
}

// metaCreateArgs are the arguments only a creating tool takes.
type metaCreateArgs struct {
	Icon          *string         `json:"icon"`
	LabelSynced   *bool           `json:"is_label_synced_with_name"`
	Color         *string         `json:"color"`
	Shortcut      *string         `json:"shortcut"`
	SkipNameField *bool           `json:"skip_name_field"`
	DefaultValue  json.RawMessage `json:"default_value"`
	Settings      json.RawMessage `json:"settings"`
	IsUnique      *bool           `json:"is_unique"`
	IsSearchable  *bool           `json:"is_searchable"`
	IsAuditLogged *bool           `json:"is_audit_logged"`
}

func (a *metaCreateArgs) hasObjectCreateArgs() bool {
	return a.Color != nil || a.Shortcut != nil || a.SkipNameField != nil
}

func (a *metaCreateArgs) hasFieldCreateArgs() bool {
	return a.DefaultValue != nil || a.Settings != nil || a.IsUnique != nil || a.IsSearchable != nil ||
		a.IsAuditLogged != nil
}

// hasCreateOnlyArgs reports whether an argument that no update takes is present.
func (a *metaWriteArgs) hasCreateOnlyArgs() bool {
	return a.hasRelationArgs() || a.Icon != nil || a.LabelSynced != nil || a.hasObjectCreateArgs() ||
		a.hasFieldCreateArgs()
}

// hasForeignObjectArgs reports whether an argument of another data model tool is present on an object creation.
func (a *metaWriteArgs) hasForeignObjectArgs() bool {
	return a.ID != "" || a.ObjectID != "" || a.Type != "" || a.Name != nil || a.Label != nil || a.IsActive != nil ||
		a.IsNullable != nil || a.Options != nil || a.hasRelationArgs() || a.hasFieldCreateArgs()
}

// hasForeignFieldArgs reports whether an argument of another data model tool is present on a field creation.
func (a *metaWriteArgs) hasForeignFieldArgs() bool {
	return a.ID != "" || a.NameSingular != nil || a.NamePlural != nil || a.LabelSingular != nil ||
		a.LabelPlural != nil || a.IsActive != nil || a.hasObjectCreateArgs()
}

func (a *metaCreateArgs) validIcon() bool { return a.Icon == nil || validViewIcon(a.Icon) }

func (a *metaCreateArgs) validObjectOptions() bool {
	return a.validIcon() && (a.Color == nil || contains(metaTagColors, *a.Color)) &&
		(a.Shortcut == nil || validMetaLabel(a.Shortcut))
}

func (a *metaCreateArgs) validFieldOptions() bool {
	return a.validIcon() && (a.DefaultValue == nil || validMetaJSON(a.DefaultValue, false)) &&
		(a.Settings == nil || validMetaJSON(a.Settings, true))
}

// validMetaJSON accepts a bounded JSON value other than null; Twenty checks it against the field type.
func validMetaJSON(raw json.RawMessage, object bool) bool {
	text := strings.TrimSpace(string(raw))
	return len(text) <= metaJSONMax && json.Valid(raw) && text != "null" && (!object || strings.HasPrefix(text, "{"))
}

// addOptional adds every given value under its Twenty name.
func addOptional(payload map[string]any, name string, value *bool) {
	if value != nil {
		payload[name] = *value
	}
}

func (a *metaCreateArgs) addCommonOptions(payload map[string]any) {
	if a.Icon != nil {
		payload["icon"] = *a.Icon
	}
	addOptional(payload, "isLabelSyncedWithName", a.LabelSynced)
}

func (a *metaCreateArgs) addObjectOptions(payload map[string]any) {
	a.addCommonOptions(payload)
	if a.Color != nil {
		payload["color"] = *a.Color
	}
	if a.Shortcut != nil {
		payload["shortcut"] = *a.Shortcut
	}
	addOptional(payload, "skipNameField", a.SkipNameField)
}

func (a *metaCreateArgs) addFieldOptions(payload map[string]any) {
	a.addCommonOptions(payload)
	if a.DefaultValue != nil {
		payload["defaultValue"] = a.DefaultValue
	}
	if a.Settings != nil {
		payload["settings"] = a.Settings
	}
	addOptional(payload, "isUnique", a.IsUnique)
	addOptional(payload, "isSearchable", a.IsSearchable)
	addOptional(payload, "isAuditLogged", a.IsAuditLogged)
}

var metaObjectsCreate = capability.Descriptor{
	ID: Provider + ".meta-objects.create", Version: 1, Title: "Create a Twenty CRM custom object",
	Description: "Create one custom object in the Twenty workspace of a connection. A new custom object is " +
		"reachable at once by a connection without object targets; a connection with object targets reaches it " +
		"only after it was entered there as a target, which Qatlas Connect never does itself. " + metaWriteNote,
	Tags:     []string{"twentycrm", "metadata", "schema", "objects", "create"},
	Risk:     metaWriteRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider, RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"name_singular":` + metaNameSchema +
		`,"name_plural":` + metaNameSchema + `,"label_singular":` + metaLabelSchema + `,"label_plural":` +
		metaLabelSchema + `,"description":` + metaDescSchema + `,` +
		metaObjectOptionSchema + `},` +
		`"required":["name_singular","name_plural","label_singular","label_plural"],"additionalProperties":false}`),
	OutputSchema: metaObjectResult,
	Arguments: []capability.Argument{
		{Name: "name_singular", Required: true, Description: "API name in the singular, camelCase, matching " + metaNamePattern},
		{Name: "name_plural", Required: true, Description: "API name in the plural, camelCase, matching " + metaNamePattern},
		{Name: "label_singular", Required: true, Description: "Display label in the singular, at most 100 characters"},
		{Name: "label_plural", Required: true, Description: "Display label in the plural, at most 100 characters"},
		{Name: "description", Description: "Description, at most 500 characters"},
		metaIconArgument,
		{Name: "color", Description: "Color of the object, one of the option colors"},
		{Name: "shortcut", Description: "Shortcut of the object, at most 100 characters"},
		{Name: "skip_name_field", Description: "True creates the object without the standard field name"},
		metaLabelSyncArgument,
	},
	Examples: []capability.Example{{Description: "Create an object",
		Arguments: json.RawMessage(`{"name_singular":"deal","name_plural":"deals","label_singular":"Deal","label_plural":"Deals"}`)}},
}

var metaFieldsCreate = capability.Descriptor{
	ID: Provider + ".meta-fields.create", Version: 1, Title: "Create a Twenty CRM field",
	Description: "Create one field on one object of the Twenty workspace of a connection, standard or custom; " +
		"Twenty decides whether the object accepts the field. " +
		"Types: " + strings.Join(metaFieldCreateTypes, ", ") + "; options are required for SELECT and MULTI_SELECT " +
		"and refused for every other type. RELATION links the object to a target object, standard and system " +
		"objects such as workspace members included, and needs target_object_id, relation_type (" +
		strings.Join(metaRelationTypes, " or ") + ", seen from the new field), and target_label, the label of the " +
		"counterpart field on the target; it refuses options and is_nullable, and the three relation arguments " +
		"are refused for every other type. " + metaRelationNote + metaWriteNote + "." + ignoredNote,
	Tags:     []string{"twentycrm", "metadata", "schema", "fields", "create"},
	Risk:     metaWriteRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider, RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"object_id":` + uuidSchema + `,"type":` +
		enumSchema(metaFieldCreateTypes) + `,"name":` + metaNameSchema + `,"label":` + metaLabelSchema +
		`,"description":` + metaDescSchema + `,"is_nullable":{"type":"boolean"},"options":` + metaOptionsSchema() +
		`,"target_object_id":` + uuidSchema + `,"relation_type":` + enumSchema(metaRelationTypes) +
		`,"target_label":` + metaLabelSchema + `,` + metaFieldOptionSchema + `},"required":["object_id","type","name","label"],"additionalProperties":false}`),
	OutputSchema: withIgnored(metaFieldSchema),
	Fields:       []capability.Field{ignoredField},
	Arguments: []capability.Argument{
		{Name: "object_id", Required: true, Description: "UUID of the object, as returned by twenty-crm.meta-objects.list"},
		{Name: "type", Required: true, Description: "Field type, one of " + strings.Join(metaFieldCreateTypes, ", ")},
		{Name: "name", Required: true, Description: "API name in camelCase, matching " + metaNamePattern},
		{Name: "label", Required: true, Description: "Display label, at most 100 characters"},
		{Name: "description", Description: "Description, at most 500 characters"},
		{Name: "is_nullable", Description: "Whether a record may leave the field empty; true when omitted"},
		{Name: "options", Description: "1 through 100 options of SELECT and MULTI_SELECT: label, value, optional color"},
		{Name: "target_object_id", Description: "Only for RELATION, required there: UUID of the target object, as returned by twenty-crm.meta-objects.list"},
		{Name: "relation_type", Description: "Only for RELATION, required there: MANY_TO_ONE or ONE_TO_MANY, seen from the new field"},
		{Name: "target_label", Description: "Only for RELATION, required there: display label of the counterpart field on the target object, at most 100 characters"},
		metaIconArgument,
		{Name: "default_value", Description: "Default value as JSON in the form Twenty uses for the type; a text literal keeps " +
			"its single quotes, such as \"'new'\". Not for RELATION"},
		{Name: "settings", Description: "Type-dependent settings as a JSON object, such as the format of a number, date, " +
			"or currency field. Not for RELATION"},
		{Name: "is_unique", Description: "Whether values of the field must be unique"},
		{Name: "is_searchable", Description: "Whether the field is searched. Needs Twenty v2.40 or newer"},
		metaLabelSyncArgument,
		{Name: "is_audit_logged", Description: "Whether changes of the field are written to the audit log. Needs Twenty " +
			"v2.40 or newer"},
	},
	Examples: []capability.Example{{Description: "Create a text field",
		Arguments: json.RawMessage(`{"object_id":"123e4567-e89b-42d3-a456-426614174000","type":"TEXT","name":"note","label":"Note"}`)},
		{Description: "Create a relation to another object",
			Arguments: json.RawMessage(`{"object_id":"123e4567-e89b-42d3-a456-426614174000","type":"RELATION","name":"owner",` +
				`"label":"Owner","target_object_id":"223e4567-e89b-42d3-a456-426614174000","relation_type":"MANY_TO_ONE",` +
				`"target_label":"Owned companies"}`)}},
}

func newMetaObjectCreate(args *metaWriteArgs) (*metaWriteChange, error) {
	if !validMetaName(args.NameSingular) || !validMetaName(args.NamePlural) || *args.NameSingular == *args.NamePlural ||
		!validMetaLabel(args.LabelSingular) || !validMetaLabel(args.LabelPlural) || !validMetaDescription(args.Description) ||
		!args.validObjectOptions() || args.hasForeignObjectArgs() {
		return nil, invalidRequest(errMetaArguments)
	}
	payload := map[string]any{"nameSingular": *args.NameSingular, "namePlural": *args.NamePlural,
		"labelSingular": *args.LabelSingular, "labelPlural": *args.LabelPlural}
	if args.Description != nil {
		payload["description"] = *args.Description
	}
	args.addObjectOptions(payload)
	change := &metaWriteChange{payload: payload}
	change.create.name = *args.NameSingular
	return change, nil
}

func newMetaFieldCreate(args *metaWriteArgs) (*metaWriteChange, error) {
	if !validUUID(args.ObjectID) || !contains(metaFieldCreateTypes, args.Type) || !validMetaName(args.Name) ||
		!validMetaLabel(args.Label) || !validMetaDescription(args.Description) || !args.validFieldOptions() ||
		args.hasForeignFieldArgs() {
		return nil, invalidRequest(errMetaArguments)
	}
	payload := map[string]any{"objectMetadataId": args.ObjectID, "type": args.Type, "name": *args.Name,
		"label": *args.Label}
	selectType := args.Type == "SELECT" || args.Type == "MULTI_SELECT"
	if selectType != (args.Options != nil) {
		return nil, invalidRequest("options are required for SELECT and MULTI_SELECT and refused for every other type")
	}
	if err := addMetaRelation(args, payload); err != nil {
		return nil, err
	}
	if args.Options != nil {
		options, err := metaOptionsPayload(*args.Options)
		if err != nil {
			return nil, err
		}
		payload["options"] = options
	}
	if args.Description != nil {
		payload["description"] = *args.Description
	}
	if args.IsNullable != nil {
		payload["isNullable"] = *args.IsNullable
	}
	args.addFieldOptions(payload)
	change := &metaWriteChange{owner: args.ObjectID, payload: payload}
	change.create.name, change.create.kind = *args.Name, args.Type
	return change, nil
}

// addMetaRelation checks the relation arguments, which only RELATION takes, and adds the relation to the payload.
func addMetaRelation(args *metaWriteArgs, payload map[string]any) error {
	if args.Type == metaRelationType {
		if !validUUID(args.TargetObjectID) || !contains(metaRelationTypes, args.RelationType) ||
			!validMetaLabel(args.TargetLabel) || args.IsNullable != nil ||
			args.DefaultValue != nil || args.Settings != nil {
			return invalidRequest("RELATION needs target_object_id, relation_type " +
				strings.Join(metaRelationTypes, " or ") + ", and target_label, and refuses is_nullable, default_value, and settings")
		}
		payload["relationCreationPayload"] = map[string]any{"targetObjectMetadataId": args.TargetObjectID,
			"targetFieldLabel": *args.TargetLabel, "targetFieldIcon": metaRelationIcon, "type": args.RelationType}
	} else if args.hasRelationArgs() {
		return invalidRequest("target_object_id, relation_type, and target_label are only for the type RELATION")
	}
	return nil
}

// CreateMetaField sends exactly one POST. It does not read the owning object, except on a connection with
// exclusions, which must know that neither side of the field is excluded: Twenty decides which objects accept
// a field, standard and system objects included, and rejects an unknown object itself.
func (c *Client) CreateMetaField(ctx context.Context, change *metaWriteChange) (*createdMetaField, error) {
	const op = "create field"
	ids := []string{change.owner}
	if target, ok := change.payload["relationCreationPayload"].(map[string]any); ok {
		if id, ok := target["targetObjectMetadataId"].(string); ok {
			ids = append(ids, id)
		}
	}
	if err := c.refuseExcludedObjects(ctx, op, ids...); err != nil {
		return nil, err
	}
	entity, err := c.metaChange(ctx, op, metaFieldUncertain, http.MethodPost, metadataFieldsPath, "createOneField",
		change.payload)
	if err != nil {
		return nil, err
	}
	field, err := projectMetaField(op, entity, "", change.create.name, change.create.kind)
	if err != nil {
		return nil, err
	}
	return &createdMetaField{MetaField: field, Ignored: ignoredArguments(change.payload, entity,
		metaFieldVersioned)}, nil
}

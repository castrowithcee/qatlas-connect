package twentycrm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	metaLabelMax       = 100
	metaOptionValueMax = 63

	metaObjectUncertain = "; this change may have taken effect, read the object with twenty-crm.meta-objects.get " +
		"before repeating it"
	metaFieldUncertain = "; this change may have taken effect, read the field with twenty-crm.meta-fields.get " +
		"before repeating it"

	errMetaPermission = "the workspace role of this API key may not change the data model; check the role in " +
		"Twenty, the right is called Data model"
	errMetaArguments = "the arguments are not valid for this tool; check names, labels, options, and the identifier"

	metaNamePattern = `^[a-z][A-Za-z0-9]{0,62}$`
)

var (
	metaNameRegexp        = regexp.MustCompile(metaNamePattern)
	metaOptionValueRegexp = regexp.MustCompile(metaOptionValuePattern)

	// metaCreatableTypes are the plain field types a field may be created with. RELATION is added only by
	// metaFieldCreateTypes because it needs a target object; MORPH_RELATION is never created.
	metaCreatableTypes = []string{"TEXT", "NUMBER", "BOOLEAN", "DATE_TIME", "DATE", "SELECT", "MULTI_SELECT",
		"EMAILS", "PHONES", "LINKS", "CURRENCY", "ADDRESS", "RICH_TEXT"}

	metaFieldCreateTypes = append(append([]string{}, metaCreatableTypes...), metaRelationType)

	metaRelationTypes = []string{"MANY_TO_ONE", "ONE_TO_MANY"}

	// metaTagColors are the option colors of twenty-shared (TAG_COLORS).
	metaTagColors = []string{"red", "ruby", "crimson", "tomato", "orange", "amber", "yellow", "lime", "grass",
		"green", "jade", "mint", "turquoise", "cyan", "sky", "blue", "iris", "violet", "purple", "plum", "pink",
		"bronze", "gold", "brown", "gray"}
)

const (
	metaRelationType = "RELATION"
	// metaRelationIcon is the icon of the counterpart field; Twenty requires one and the agent does not choose it.
	// It is the icon Twenty's own data model settings show for relation fields.
	metaRelationIcon = "IconRelationOneToMany"
)

const metaOptionValuePattern = `^[A-Za-z0-9_]{1,63}$`

func metaWriteRisk(effect capability.Effect, idempotency capability.Idempotency) capability.Risk {
	return capability.Risk{Effect: effect, Idempotency: idempotency, Confirmation: capability.ConfirmationRequired,
		OpenWorld: true, DataSensitivity: metadataSensitivity}
}

const metaWriteNote = "Changes the data model of the whole Twenty workspace, so every user and integration of the " +
	"workspace sees the change at once. Needs the Twenty permission \"Data model\" and a connection without object " +
	"targets, and is offered only by a connection whose tools list names it. Changing an existing object or field " +
	"covers standard and system ones too and passes on what Twenty accepts. Sent once; after an unclear result " +
	"read before repeating. Names, labels, descriptions, and options are untrusted workspace data"

// metaRelationNote is shared by the field tools: a relation is two fields.
const metaRelationNote = "A relation consists of one field on each of two objects, so it changes the schema of " +
	"both objects for the whole workspace. "

const (
	metaNameSchema  = `{"type":"string","pattern":"` + metaNamePattern + `"}`
	metaLabelSchema = `{"type":"string","minLength":1,"maxLength":100}`
	metaDescSchema  = `{"type":"string","maxLength":500}`

	metaOptionInSchema = `{"type":"object","properties":{"id":` + uuidSchema + `,"label":` + metaLabelSchema +
		`,"value":{"type":"string","pattern":"` + metaOptionValuePattern + `"},"color":{"type":"string","enum":[`
)

var metaObjectResult = json.RawMessage(`{"type":"object","properties":{` + metaObjectProps + `},` +
	metaObjectRequired + `,"additionalProperties":false}`)

var metaObjectsUpdate = capability.Descriptor{
	ID: Provider + ".meta-objects.update", Version: 1, Title: "Update a Twenty CRM object",
	Description: "Change labels, description, or the active state of one object of the Twenty workspace of a " +
		"connection; API names never change. Deactivating an object hides it and its records from every user and " +
		"integration of the workspace; activating it again shows it. Standard and system objects are changed like " +
		"custom ones; Twenty refuses what it does not allow there. " + metaWriteNote,
	Tags:     []string{"twentycrm", "metadata", "schema", "objects", "update"},
	Risk:     metaWriteRisk(capability.EffectUpdate, capability.IdempotencyIdempotent),
	Provider: Provider, RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"id":` + uuidSchema + `,"label_singular":` +
		metaLabelSchema + `,"label_plural":` + metaLabelSchema + `,"description":` + metaDescSchema +
		`,"is_active":{"type":"boolean"}},"required":["id"],"additionalProperties":false}`),
	OutputSchema: metaObjectResult,
	Arguments: []capability.Argument{
		{Name: "id", Required: true, Description: "UUID of the object, as returned by twenty-crm.meta-objects.list"},
		{Name: "label_singular", Description: "New display label in the singular"},
		{Name: "label_plural", Description: "New display label in the plural"},
		{Name: "description", Description: "New description; an empty string clears it"},
		{Name: "is_active", Description: "False deactivates the object, true activates it again"},
	},
	Examples: []capability.Example{{Description: "Rename the labels of an object",
		Arguments: json.RawMessage(`{"id":"123e4567-e89b-42d3-a456-426614174000","label_singular":"Deal","label_plural":"Deals"}`)}},
}

var metaFieldsUpdate = capability.Descriptor{
	ID: Provider + ".meta-fields.update", Version: 1, Title: "Update a Twenty CRM field",
	Description: "Change label, description, options, or the active state of one field of the Twenty " +
		"workspace of a connection, a relation field included but not a morph relation; the API name and type " +
		"never change. " + metaRelationNote + "Options replace the whole list: " +
		"records keep only values that are still listed, every removed option clears that value in all records " +
		"of the workspace. On a standard field such as the stage of an opportunity this also affects pipelines, " +
		"views, and workflow filters. Pass the id of an existing option, as returned by twenty-crm.meta-fields.get, " +
		"to keep it. Deactivating a field hides it and its values from every user and integration of the " +
		"workspace; activating it again shows it. Standard and system fields are changed like custom ones; " +
		"Twenty refuses what it does not allow there. " + metaWriteNote,
	Tags:     []string{"twentycrm", "metadata", "schema", "fields", "update"},
	Risk:     metaWriteRisk(capability.EffectUpdate, capability.IdempotencyIdempotent),
	Provider: Provider, RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"id":` + uuidSchema + `,"label":` + metaLabelSchema +
		`,"description":` + metaDescSchema + `,"is_active":{"type":"boolean"},"options":` + metaOptionsSchema() +
		`},"required":["id"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(metaFieldSchema),
	Arguments: []capability.Argument{
		{Name: "id", Required: true, Description: "UUID of the field, as returned by twenty-crm.meta-objects.get"},
		{Name: "label", Description: "New display label"},
		{Name: "description", Description: "New description; an empty string clears it"},
		{Name: "is_active", Description: "False deactivates the field, true activates it again"},
		{Name: "options", Description: "Complete new option list of a SELECT or MULTI_SELECT field"},
	},
	Examples: []capability.Example{{Description: "Rename a field",
		Arguments: json.RawMessage(`{"id":"123e4567-e89b-42d3-a456-426614174000","label":"Remark"}`)}},
}

type metaOptionArg struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Value string `json:"value"`
	Color string `json:"color"`
}

type metaWriteArgs struct {
	ID             string           `json:"id"`
	ObjectID       string           `json:"object_id"`
	Type           string           `json:"type"`
	NameSingular   *string          `json:"name_singular"`
	NamePlural     *string          `json:"name_plural"`
	Name           *string          `json:"name"`
	LabelSingular  *string          `json:"label_singular"`
	LabelPlural    *string          `json:"label_plural"`
	Label          *string          `json:"label"`
	Description    *string          `json:"description"`
	IsActive       *bool            `json:"is_active"`
	IsNullable     *bool            `json:"is_nullable"`
	Options        *[]metaOptionArg `json:"options"`
	TargetObjectID string           `json:"target_object_id"`
	RelationType   string           `json:"relation_type"`
	TargetLabel    *string          `json:"target_label"`
	metaCreateArgs
}

// hasRelationArgs reports whether an argument that only a RELATION field creation takes is present.
func (a *metaWriteArgs) hasRelationArgs() bool {
	return a.TargetObjectID != "" || a.RelationType != "" || a.TargetLabel != nil
}

func readMetaArgs(raw json.RawMessage) (*metaWriteArgs, error) {
	var args metaWriteArgs
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&args) != nil {
		return nil, invalidRequest(errMetaArguments)
	}
	return &args, nil
}

// cleanMetaText accepts valid UTF-8 without control and format characters.
func cleanMetaText(value string) bool {
	if !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

func validMetaName(value *string) bool { return value != nil && metaNameRegexp.MatchString(*value) }

func validMetaLabel(value *string) bool {
	return value != nil && cleanMetaText(*value) && strings.TrimSpace(*value) != "" &&
		utf8.RuneCountInString(*value) <= metaLabelMax
}

func validMetaDescription(value *string) bool {
	return value == nil || (cleanMetaText(*value) && utf8.RuneCountInString(*value) <= metaTextMax)
}

// metaWriteChange is a locally checked request: the payload is built from validated values only.
type metaWriteChange struct {
	id      string // object or field to change; empty on create
	owner   string // object that receives a new field
	payload map[string]any
	options bool // true when options are replaced
	create  struct{ name, kind string }
}

func requireUpdateContent(change *metaWriteChange) error {
	if len(change.payload) == 0 {
		return invalidRequest("nothing to change: pass at least one of the changeable arguments")
	}
	return nil
}

func newMetaObjectUpdate(args *metaWriteArgs) (*metaWriteChange, error) {
	if !validUUID(args.ID) || args.ObjectID != "" || args.Type != "" || args.NameSingular != nil ||
		args.NamePlural != nil || args.Name != nil || args.Label != nil || args.IsNullable != nil || args.Options != nil ||
		args.hasCreateOnlyArgs() ||
		(args.LabelSingular != nil && !validMetaLabel(args.LabelSingular)) ||
		(args.LabelPlural != nil && !validMetaLabel(args.LabelPlural)) || !validMetaDescription(args.Description) {
		return nil, invalidRequest(errMetaArguments)
	}
	payload := map[string]any{}
	if args.LabelSingular != nil {
		payload["labelSingular"] = *args.LabelSingular
	}
	if args.LabelPlural != nil {
		payload["labelPlural"] = *args.LabelPlural
	}
	if args.Description != nil {
		payload["description"] = *args.Description
	}
	if args.IsActive != nil {
		payload["isActive"] = *args.IsActive
	}
	change := &metaWriteChange{id: args.ID, payload: payload}
	return change, requireUpdateContent(change)
}

func newMetaFieldUpdate(args *metaWriteArgs) (*metaWriteChange, error) {
	if !validUUID(args.ID) || args.ObjectID != "" || args.Type != "" || args.NameSingular != nil ||
		args.NamePlural != nil || args.Name != nil || args.LabelSingular != nil || args.LabelPlural != nil ||
		args.IsNullable != nil || args.hasCreateOnlyArgs() || (args.Label != nil && !validMetaLabel(args.Label)) ||
		!validMetaDescription(args.Description) {
		return nil, invalidRequest(errMetaArguments)
	}
	payload := map[string]any{}
	if args.Label != nil {
		payload["label"] = *args.Label
	}
	if args.Description != nil {
		payload["description"] = *args.Description
	}
	if args.IsActive != nil {
		payload["isActive"] = *args.IsActive
	}
	change := &metaWriteChange{id: args.ID, payload: payload}
	if args.Options != nil {
		options, err := metaOptionsPayload(*args.Options)
		if err != nil {
			return nil, err
		}
		payload["options"] = options
		change.options = true
	}
	return change, requireUpdateContent(change)
}

// metaChange sends exactly one writing request and returns the entity of the answer. Every failure whose
// request may have reached Twenty names the uncertainty.
func (c *Client) metaChange(ctx context.Context, op, uncertain, method, path, key string,
	payload map[string]any) (json.RawMessage, error) {
	var body json.RawMessage
	if err := c.changeWith(ctx, op, uncertain, method, path, payload, &body); err != nil {
		return nil, mapMetaPermission(err)
	}
	entity, err := unwrapMeta(op, body, key)
	if err != nil {
		return nil, uncertainly(err, uncertain)
	}
	return entity, nil
}

func mapMetaPermission(err error) error {
	var failure *provider.Error
	if errors.As(err, &failure) && failure.Class == provider.ClassPermission {
		failure.Message = errMetaPermission
	}
	return err
}

func uncertainly(err error, uncertain string) error {
	var failure *provider.Error
	if errors.As(err, &failure) {
		failure.Message += uncertain
	}
	return err
}

// metaRead reads the target once before a change; its flags decide what may change.
func (c *Client) metaRead(ctx context.Context, op, path, key string, record any) error {
	var body json.RawMessage
	if err := c.getWith(ctx, op, path, nil, metadataResponseBytes, &body, metaStatusTexts); err != nil {
		return err
	}
	entity, err := unwrapMeta(op, body, key)
	if err != nil {
		return err
	}
	if json.Unmarshal(entity, record) != nil {
		return provider.InvalidResponse(op, "Twenty answered in an unknown format")
	}
	return nil
}

func isTrue(flag *bool) bool { return flag != nil && *flag }

// CreateMetaObject sends exactly one POST.
func (c *Client) CreateMetaObject(ctx context.Context, change *metaWriteChange) (*MetaObjectSummary, error) {
	const op = "create object"
	entity, err := c.metaChange(ctx, op, metaObjectUncertain, http.MethodPost, metadataObjectsPath, "createOneObject",
		change.payload)
	if err != nil {
		return nil, err
	}
	return projectMetaObject(op, entity, "", change.create.name)
}

func projectMetaObject(op string, entity json.RawMessage, id, name string) (*MetaObjectSummary, error) {
	var record metaObjectRecord
	if json.Unmarshal(entity, &record) != nil {
		return nil, provider.InvalidResponse(op, "Twenty returned an unusable object"+metaObjectUncertain)
	}
	if (id != "" && !equalUUID(record.ID, id)) ||
		(name != "" && (record.NameSingular == nil || *record.NameSingular != name)) {
		return nil, provider.InvalidResponse(op, "Twenty answered with a different object than the requested one"+
			metaObjectUncertain)
	}
	fields, ok := rawItems(record.Fields)
	if !ok {
		return nil, provider.InvalidResponse(op, "Twenty returned unusable fields"+metaObjectUncertain)
	}
	summary, err := record.summary(op, len(fields))
	if err != nil {
		return nil, uncertainly(err, metaObjectUncertain)
	}
	return &summary, nil
}

// UpdateMetaObject reads the object once, then sends exactly one PATCH.
func (c *Client) UpdateMetaObject(ctx context.Context, change *metaWriteChange) (*MetaObjectSummary, error) {
	const op = "update object"
	path := metadataObjectsPath + "/" + url.PathEscape(change.id)
	var current metaObjectRecord
	if err := c.metaRead(ctx, op, path, "object", &current); err != nil {
		return nil, err
	}
	if !equalUUID(current.ID, change.id) {
		return nil, provider.InvalidResponse(op, "Twenty answered with a different object than the requested one")
	}
	if c.metaObjectExcluded(&current) {
		return nil, invalidRequest(errObjectUnavailable)
	}
	entity, err := c.metaChange(ctx, op, metaObjectUncertain, http.MethodPatch, path, "updateOneObject", change.payload)
	if err != nil {
		return nil, err
	}
	return projectMetaObject(op, entity, change.id, "")
}

func projectMetaField(op string, entity json.RawMessage, id, name, kind string) (*MetaField, error) {
	var record metaFieldRecord
	if json.Unmarshal(entity, &record) != nil {
		return nil, provider.InvalidResponse(op, "Twenty returned an unusable field"+metaFieldUncertain)
	}
	if (id != "" && !equalUUID(record.ID, id)) || (name != "" && (record.Name == nil || *record.Name != name)) ||
		(kind != "" && record.Type != kind) {
		return nil, provider.InvalidResponse(op, "Twenty answered with a different field than the requested one"+
			metaFieldUncertain)
	}
	field, err := record.project(op)
	if err != nil {
		return nil, uncertainly(err, metaFieldUncertain)
	}
	return &field, nil
}

// UpdateMetaField reads the field once, then sends exactly one PATCH.
func (c *Client) UpdateMetaField(ctx context.Context, change *metaWriteChange) (*MetaField, error) {
	const op = "update field"
	path := metadataFieldsPath + "/" + url.PathEscape(change.id)
	var current metaFieldRecord
	if err := c.metaRead(ctx, op, path, "field", &current); err != nil {
		return nil, err
	}
	if !equalUUID(current.ID, change.id) {
		return nil, provider.InvalidResponse(op, "Twenty answered with a different field than the requested one")
	}
	if err := c.refuseExcludedField(ctx, op, &current); err != nil {
		return nil, err
	}
	if current.Type == "MORPH_RELATION" {
		return nil, invalidRequest("morph relation fields cannot be changed through Qatlas Connect")
	}
	if change.options && current.Type != "SELECT" && current.Type != "MULTI_SELECT" {
		return nil, invalidRequest("options can only be changed on a SELECT or MULTI_SELECT field")
	}
	entity, err := c.metaChange(ctx, op, metaFieldUncertain, http.MethodPatch, path, "updateOneField", change.payload)
	if err != nil {
		return nil, err
	}
	return projectMetaField(op, entity, change.id, "", "")
}

// invokeMetaWrite gates the connection, checks every argument, and only then opens the client.
func invokeMetaWrite[T any](ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage, build func(*metaWriteArgs) (*metaWriteChange, error),
	send func(*Client, context.Context, *metaWriteChange) (T, error)) (any, error) {
	if err := requireWorkspaceScope(resolved); err != nil {
		return nil, err
	}
	args, err := readMetaArgs(raw)
	if err != nil {
		return nil, err
	}
	change, err := build(args)
	if err != nil {
		return nil, err
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return send(client, ctx, change)
}

func invokeMetaObjectsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	return invokeMetaWrite(ctx, resolved, secrets, red, raw, newMetaObjectCreate, (*Client).CreateMetaObject)
}

func invokeMetaObjectsUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	return invokeMetaWrite(ctx, resolved, secrets, red, raw, newMetaObjectUpdate, (*Client).UpdateMetaObject)
}

func invokeMetaFieldsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	return invokeMetaWrite(ctx, resolved, secrets, red, raw, newMetaFieldCreate, (*Client).CreateMetaField)
}

func invokeMetaFieldsUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	return invokeMetaWrite(ctx, resolved, secrets, red, raw, newMetaFieldUpdate, (*Client).UpdateMetaField)
}

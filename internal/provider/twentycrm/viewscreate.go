package twentycrm

import (
	"encoding/json"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

const viewGroupLoadLimitMax = 10000

var viewCreateOptionSchema = `"position":` + viewColumnPositionSchema + `,"is_compact":{"type":"boolean"},` +
	`"should_hide_empty_groups":{"type":"boolean"},"should_display_groups_as_tabs":{"type":"boolean"},` +
	`"group_load_limit":{"type":"integer","minimum":1,"maximum":10000},` +
	`"kanban_column_width":{"type":"integer","minimum":150,"maximum":400},` +
	`"kanban_aggregate_operation":` + enumSchema(chartAggregateOperations) +
	`,"kanban_aggregate_operation_field_id":` + uuidSchema + `,"list_pinned_field_id":` + uuidSchema

// viewVersioned are the members of a new view that need a minimum Twenty version.
var viewVersioned = map[string]string{"shouldDisplayGroupsAsTabs": "should_display_groups_as_tabs",
	"listPinnedFieldMetadataId": "list_pinned_field_id", "groupLoadLimit": "group_load_limit"}

// createdView is the answer of views.create.
type createdView struct {
	*ViewSummary
	Ignored []string `json:"ignored,omitempty"`
}

// viewCreateOptions are the settings only views.create takes.
type viewCreateOptions struct {
	Position          *float64 `json:"position"`
	IsCompact         *bool    `json:"is_compact"`
	HideEmptyGroups   *bool    `json:"should_hide_empty_groups"`
	GroupsAsTabs      *bool    `json:"should_display_groups_as_tabs"`
	GroupLoadLimit    *int     `json:"group_load_limit"`
	KanbanColumnWidth *int     `json:"kanban_column_width"`
	KanbanOperation   *string  `json:"kanban_aggregate_operation"`
	KanbanFieldID     *string  `json:"kanban_aggregate_operation_field_id"`
	ListPinnedFieldID *string  `json:"list_pinned_field_id"`
}

// hasCreateOnly reports whether an argument that views.update does not take is present.
func (a *viewWriteArgs) hasCreateOnly() bool {
	return a.CalendarLayout != "" || a.CalendarFieldID != "" || a.CalendarEndFieldID != "" ||
		a.viewCreateOptions != (viewCreateOptions{})
}

func intWithin(value *int, least, most int) bool {
	return value == nil || (*value >= least && *value <= most)
}

func absentOrUUID(id *string) bool { return id == nil || validUUID(*id) }

func (a *viewCreateOptions) validValues() bool {
	return (a.Position == nil || (*a.Position >= 0 && *a.Position <= viewColumnPositionMax)) &&
		intWithin(a.GroupLoadLimit, 1, viewGroupLoadLimitMax) && intWithin(a.KanbanColumnWidth, 150, 400) &&
		(a.KanbanOperation == nil || contains(chartAggregateOperations, *a.KanbanOperation)) &&
		absentOrUUID(a.KanbanFieldID) && absentOrUUID(a.ListPinnedFieldID)
}

func addGiven[T any](payload map[string]any, name string, value *T) {
	if value != nil {
		payload[name] = *value
	}
}

// addViewOptions checks which view type takes each setting and adds the given ones to the request.
func (a *viewCreateOptions) addViewOptions(change *viewChange) error {
	kanban := a.KanbanColumnWidth != nil || a.KanbanOperation != nil || a.KanbanFieldID != nil
	if (kanban && change.kind != "KANBAN") || (a.ListPinnedFieldID != nil && change.kind != "LIST") {
		return invalidRequest("kanban arguments are only for KANBAN views, list_pinned_field_id only for LIST views")
	}
	if a.KanbanFieldID != nil && a.KanbanOperation == nil {
		return invalidRequest("kanban_aggregate_operation_field_id needs kanban_aggregate_operation")
	}
	payload := change.payload
	addGiven(payload, "position", a.Position)
	addGiven(payload, "isCompact", a.IsCompact)
	addGiven(payload, "shouldHideEmptyGroups", a.HideEmptyGroups)
	addGiven(payload, "shouldDisplayGroupsAsTabs", a.GroupsAsTabs)
	addGiven(payload, "groupLoadLimit", a.GroupLoadLimit)
	addGiven(payload, "kanbanColumnWidth", a.KanbanColumnWidth)
	addGiven(payload, "kanbanAggregateOperation", a.KanbanOperation)
	for name, id := range map[string]*string{"kanbanAggregateOperationFieldMetadataId": a.KanbanFieldID,
		"listPinnedFieldMetadataId": a.ListPinnedFieldID} {
		if id != nil {
			payload[name] = strings.ToLower(*id)
			change.fields = append(change.fields, *id)
		}
	}
	return nil
}

var viewsCreate = capability.Descriptor{
	ID: Provider + ".views.create", Version: 1, Title: "Create a Twenty CRM view",
	Description: "Create one view of the given type for one object of the Twenty workspace of a connection, without " +
		"columns, filters, sorts, or groups. A KANBAN view needs a SELECT field to group by; a CALENDAR view needs a " +
		"DATE or DATE_TIME field and a layout. The object and every field are checked against the data model first, " +
		"which needs the permission \"Data model\" as well. " + viewWriteNote + "." + ignoredNote,
	Tags:     []string{"twentycrm", "views", "create"},
	Risk:     viewWriteRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider, RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"name":` + viewNameSchema + `,"object_id":` +
		uuidSchema + `,"type":` + enumSchema(viewCreatableTypes) + `,"icon":` + viewIconSchema +
		`,"main_group_by_field_id":` + uuidSchema + `,"calendar_layout":` + enumSchema(viewCalendarLayouts) +
		`,"calendar_field_id":` + uuidSchema + `,"calendar_end_field_id":` + uuidSchema +
		`,` + viewCreateOptionSchema + `},"required":["name","object_id"],"additionalProperties":false}`),
	OutputSchema: withIgnored(string(viewResult)),
	Fields:       []capability.Field{ignoredField},
	Arguments: []capability.Argument{
		{Name: "name", Required: true, Description: "View name, at most 100 characters, without ' \" \\ ; . = * /"},
		{Name: "object_id", Required: true, Description: "UUID of the object, as returned by twenty-crm.meta-objects.list"},
		{Name: "type", Description: "View type, one of " + strings.Join(viewCreatableTypes, ", ") + "; TABLE when omitted"},
		{Name: "icon", Description: "Icon name such as IconList, matching " + viewIconPattern + "; " + viewDefaultIcon + " when omitted"},
		{Name: "main_group_by_field_id", Description: "UUID of a SELECT field of the object; required for KANBAN, refused otherwise"},
		{Name: "calendar_layout", Description: "One of " + strings.Join(viewCalendarLayouts, ", ") + "; required for CALENDAR, refused otherwise"},
		{Name: "calendar_field_id", Description: "UUID of a DATE or DATE_TIME field of the object; required for CALENDAR, refused otherwise"},
		{Name: "calendar_end_field_id", Description: "UUID of an end field of the same type as calendar_field_id; CALENDAR only"},
		{Name: "position", Description: "Position of the view in the list, a number from 0 through 1000000"},
		{Name: "is_compact", Description: "Whether rows are compact"},
		{Name: "should_hide_empty_groups", Description: "Whether empty groups are hidden"},
		{Name: "should_display_groups_as_tabs", Description: "Whether groups are shown as tabs. Needs Twenty v2.58 or newer"},
		{Name: "group_load_limit", Description: "How many records each group loads at first, an integer from 1 through 10000. " +
			"Needs Twenty v2.42 or newer; v2.74 accepts 8, 25, 50, and 100"},
		{Name: "kanban_column_width", Description: "Width of a kanban column, an integer from 150 through 400; KANBAN only"},
		{Name: "kanban_aggregate_operation", Description: "Aggregate of the kanban columns, one of " +
			strings.Join(chartAggregateOperations, ", ") + "; KANBAN only"},
		{Name: "kanban_aggregate_operation_field_id", Description: "UUID of the field of the object the kanban aggregate " +
			"runs over; KANBAN only, needs kanban_aggregate_operation"},
		{Name: "list_pinned_field_id", Description: "UUID of the pinned field of the object; LIST only. Needs Twenty v2.65 " +
			"or newer"},
	},
	Examples: []capability.Example{{Description: "Create a table view",
		Arguments: json.RawMessage(`{"name":"Open deals","object_id":"123e4567-e89b-42d3-a456-426614174000"}`)}},
}

func newViewCreate(args *viewWriteArgs) (*viewChange, error) {
	kind := args.Type
	if kind == "" {
		kind = "TABLE"
	}
	icon := args.Icon
	if icon == nil {
		defaultIcon := viewDefaultIcon
		icon = &defaultIcon
	}
	if args.ID != "" || !validViewName(args.Name) || !validUUID(args.ObjectID) || !contains(viewCreatableTypes, kind) ||
		!validViewIcon(icon) || !optionalFieldID(args.MainGroupByFieldID) || !optionalFieldID(args.CalendarFieldID) ||
		!optionalFieldID(args.CalendarEndFieldID) || !args.validValues() {
		return nil, invalidRequest(errViewArguments)
	}
	change := &viewChange{kind: kind, object: args.ObjectID, main: args.MainGroupByFieldID}
	// The visibility is fixed: a personal view of a key without a user would belong to nobody.
	change.payload = map[string]any{"name": *args.Name, "objectMetadataId": args.ObjectID, "type": kind, "icon": *icon,
		"visibility": "WORKSPACE"}
	if err := addViewKind(args, change); err != nil {
		return nil, err
	}
	if err := args.addViewOptions(change); err != nil {
		return nil, err
	}
	return change, nil
}

// addViewKind checks the arguments that depend on the view type and adds them to the request.
func addViewKind(args *viewWriteArgs, change *viewChange) error {
	calendar := args.CalendarLayout != "" || args.CalendarFieldID != "" || args.CalendarEndFieldID != ""
	switch change.kind {
	case "KANBAN":
		if args.MainGroupByFieldID == "" || calendar {
			return invalidRequest("a KANBAN view needs main_group_by_field_id and takes no calendar argument")
		}
		change.payload["mainGroupByFieldMetadataId"] = args.MainGroupByFieldID
	case "CALENDAR":
		if args.MainGroupByFieldID != "" || args.CalendarFieldID == "" || !contains(viewCalendarLayouts, args.CalendarLayout) {
			return invalidRequest("a CALENDAR view needs calendar_layout and calendar_field_id and takes " +
				"no main_group_by_field_id")
		}
		change.payload["calendarLayout"] = args.CalendarLayout
		change.payload["calendarFieldMetadataId"] = args.CalendarFieldID
		change.dates = []string{args.CalendarFieldID}
		if args.CalendarEndFieldID != "" {
			change.payload["calendarEndFieldMetadataId"] = args.CalendarEndFieldID
			change.dates = append(change.dates, args.CalendarEndFieldID)
		}
	default:
		if args.MainGroupByFieldID != "" || calendar {
			return invalidRequest("only KANBAN and CALENDAR views take grouping or calendar arguments")
		}
	}
	return nil
}

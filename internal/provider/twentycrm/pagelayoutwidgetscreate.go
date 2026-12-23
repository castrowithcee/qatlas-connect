package twentycrm

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// widgetVersioned are the members of a new widget that need a minimum Twenty version.
var widgetVersioned = map[string]string{"conditionalAvailability": "conditional_availability"}

var pagelayoutwidgetsCreate = capability.Descriptor{
	ID: Provider + ".page-layout-widgets.create", Version: 1, Title: "Add a widget to a Twenty CRM dashboard tab",
	Description: "Add one rich text widget (Markdown), one table widget, or one chart widget (GRAPH) to a tab of a " +
		"dashboard layout of the Twenty workspace of a connection. Tab and layout are read first; the layout must be " +
		"a live dashboard layout. A table widget shows a custom table view of the whole workspace that is read first " +
		"too, never an index, standard, personal, or widget view, and takes the object of that view. A chart widget " +
		"is an aggregate number, bar, line, or pie chart of the records of one object, whose schema is read first and " +
		"needs the Twenty permission \"Data model\" too; every field must belong to the object, be active, and not be " +
		"a system field. Filters are simple and checked like those of twenty-crm.view-filters.create: " + viewFilterNote +
		"Display options are only the ones named as arguments. Qatlas Connect builds the widget configuration itself. Other " +
		"widget types are not offered. " + widgetWriteNote + "." + ignoredNote,
	Tags:     []string{"twentycrm", "dashboards", "pagelayoutwidgets", "create"},
	Risk:     pageLayoutWriteRisk,
	Provider: Provider, RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"tab_id":` + uuidSchema + `,"type":{"type":"string",` +
		`"enum":["STANDALONE_RICH_TEXT","RECORD_TABLE","GRAPH"]},"title":{"type":"string","minLength":1,"maxLength":100},` +
		`"position":` + widgetGridPositionSchema + `,"markdown":{"type":"string","minLength":1,"maxLength":20000},` +
		`"view_id":` + uuidSchema + `,"conditional_availability":` + conditionalRuleSchema + `,` +
		chartInputProperties +
		`},"required":["tab_id","type","title","position"],"additionalProperties":false}`),
	OutputSchema: withIgnored(widgetResultSchema),
	Arguments: append([]capability.Argument{
		{Name: "tab_id", Required: true, Description: "UUID of the dashboard tab, as returned by twenty-crm.page-layouts.get"},
		{Name: "type", Required: true, Description: "STANDALONE_RICH_TEXT, RECORD_TABLE, or GRAPH"},
		{Name: "title", Required: true, Description: "Widget title, 1 through 100 characters, without control characters"},
		widgetPositionArgument,
		{Name: "markdown", Description: "Only for STANDALONE_RICH_TEXT and required there: the text as Markdown, 1 through " +
			"20000 characters, without control characters other than line breaks and tabs"},
		{Name: "view_id", Description: "Only for RECORD_TABLE and required there: UUID of a custom table view of the " +
			"whole workspace, as returned by twenty-crm.views.list; never an index, standard, or personal view"},
		{Name: "conditional_availability", Description: "Visibility rule of the widget, " + conditionalRuleForm +
			". Needs Twenty v2.63 or newer"},
	}, chartArguments...),
	Fields: []capability.Field{
		{Name: "id", Description: "The new widget; use it with twenty-crm.page-layout-widgets.update"},
		{Name: "tab_id", Description: "The dashboard tab that holds the widget"},
		{Name: "title", Description: "Title of the widget, untrusted data"},
		{Name: "chart_type", Description: "Type of a chart widget"},
		ignoredField,
	},
	Examples: []capability.Example{{Description: "Add a note",
		Arguments: json.RawMessage(`{"tab_id":"123e4567-e89b-42d3-a456-426614174000","type":"STANDALONE_RICH_TEXT",` +
			`"title":"Notes","position":{"row":0,"column":0,"row_span":4,"column_span":6},"markdown":"# Goals"}`)},
		{Description: "Add a bar chart of the sum of an amount per stage",
			Arguments: json.RawMessage(`{"tab_id":"123e4567-e89b-42d3-a456-426614174000","type":"GRAPH",` +
				`"title":"Amount per stage","position":{"row":4,"column":0,"row_span":6,"column_span":6},` +
				`"chart_type":"BAR_CHART","object_id":"123e4567-e89b-42d3-a456-426614174001",` +
				`"aggregate_field_id":"123e4567-e89b-42d3-a456-426614174002","aggregate_operation":"SUM",` +
				`"group_by_field_id":"123e4567-e89b-42d3-a456-426614174003","bar_layout":"VERTICAL"}`)}},
}

// pageLayoutWidgetCreate is the whole body of a widget create; Qatlas builds every member.
type pageLayoutWidgetCreate struct {
	PageLayoutTabID  string             `json:"pageLayoutTabId"`
	Title            string             `json:"title"`
	Type             string             `json:"type"`
	ObjectMetadataID string             `json:"objectMetadataId,omitempty"`
	Position         widgetGridPosition `json:"position"`
	Configuration    any                `json:"configuration"`

	ConditionalAvailability json.RawMessage `json:"conditionalAvailability,omitempty"`
}

type dashboardWidgetArgs struct {
	TabID    string              `json:"tab_id"`
	Type     string              `json:"type"`
	Title    string              `json:"title"`
	Position *widgetPositionArgs `json:"position"`
	Markdown *string             `json:"markdown"`
	ViewID   *string             `json:"view_id"`
	Rule     json.RawMessage     `json:"conditional_availability"`
	chartArgs
}

func invokePageLayoutWidgetsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	if err := requireWorkspaceScope(resolved); err != nil {
		return nil, err
	}
	var args dashboardWidgetArgs
	if json.Unmarshal(raw, &args) != nil {
		return nil, providerError("add dashboard widget", "the validated arguments could not be read")
	}
	request, err := newWidgetCreate(&args)
	if err != nil {
		return nil, err
	}
	if err := addWidgetContent(&args, &request); err != nil {
		return nil, err
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.CreatePageLayoutWidget(ctx, request)
}

// newWidgetCreate checks the arguments every widget type takes.
func newWidgetCreate(args *dashboardWidgetArgs) (widgetCreateRequest, error) {
	var none widgetCreateRequest
	if !validUUID(args.TabID) {
		return none, invalidRequest("tab_id must be a UUID")
	}
	title, ok := widgetTitle(args.Title)
	if !ok {
		return none, invalidRequest(errWidgetTitle)
	}
	position, ok := gridPosition(args.Position)
	if !ok {
		return none, invalidRequest(errWidgetPosition)
	}
	if args.Rule != nil && !validConditionalRule(args.Rule) {
		return none, invalidRequest(errConditionalRule)
	}
	return widgetCreateRequest{body: pageLayoutWidgetCreate{PageLayoutTabID: strings.ToLower(args.TabID), Title: title,
		Type: args.Type, Position: *position, ConditionalAvailability: args.Rule}}, nil
}

// addWidgetContent checks the arguments of the widget type and adds its configuration.
func addWidgetContent(args *dashboardWidgetArgs, request *widgetCreateRequest) error {
	switch {
	case args.Type == widgetTypeRichText && args.Markdown != nil && args.ViewID == nil && !args.given():
		if !widgetTextClean(*args.Markdown, dashboardMarkdownMax, true) {
			return invalidRequest(errWidgetMarkdown)
		}
		configuration := widgetRichTextConfiguration{ConfigurationType: widgetTypeRichText}
		configuration.Body.Markdown = *args.Markdown
		request.body.Configuration = configuration
	case args.Type == widgetTypeTable && args.ViewID != nil && args.Markdown == nil && !args.given():
		if !validUUID(*args.ViewID) {
			return invalidRequest("view_id must be a UUID")
		}
		request.viewID = strings.ToLower(*args.ViewID)
		request.body.Configuration = widgetTableConfiguration{ConfigurationType: widgetTypeTable, ViewID: request.viewID}
	case args.Type == widgetTypeGraph && args.Markdown == nil && args.ViewID == nil && args.ChartType != "":
		return addWidgetChart(args, request)
	default:
		return invalidRequest(errWidgetType)
	}
	return nil
}

// addWidgetChart takes the chart arguments; the configuration is built after the object schema was read.
func addWidgetChart(args *dashboardWidgetArgs, request *widgetCreateRequest) error {
	if !validUUID(args.ObjectID) {
		return invalidRequest("object_id must be a UUID")
	}
	request.body.Type = widgetTypeGraph
	request.chart = &args.chartArgs
	return nil
}

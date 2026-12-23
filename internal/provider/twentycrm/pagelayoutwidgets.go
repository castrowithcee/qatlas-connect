package twentycrm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	pageLayoutWidgetsPath = "/rest/metadata/pageLayoutWidgets"

	dashboardWidgetTitleMax = 100
	// dashboardMarkdownMax keeps a note readable on a dashboard and far below the request size limit.
	dashboardMarkdownMax = 20000

	// The grid of Twenty is 12 columns wide and 100 rows high.
	widgetGridColumns = 12
	widgetGridRows    = 100

	widgetTypeRichText = "STANDALONE_RICH_TEXT"
	widgetTypeTable    = "RECORD_TABLE"

	pageLayoutWidgetCreateUncertain = "; this change may have taken effect, read the layout with " +
		"twenty-crm.page-layouts.get before repeating it, because repeating it can create a second widget"
	pageLayoutWidgetUpdateUncertain = "; this change may have taken effect, read the layout with " +
		"twenty-crm.page-layouts.get before repeating it"

	errWidgetPosition = "position needs row from 0 through 99, column from 0 through 11, row_span from 1 through 100, " +
		"and column_span from 1 through 12 as integers, with column + column_span at most 12 and row + row_span at most 100"
	errWidgetTitle    = "title must be 1 through 100 characters without control characters"
	errWidgetMarkdown = "markdown must be 1 through 20000 characters without control characters other than line breaks and tabs"
	errWidgetType     = "type must be STANDALONE_RICH_TEXT, RECORD_TABLE, or GRAPH; markdown belongs to " +
		"STANDALONE_RICH_TEXT, view_id to RECORD_TABLE, and the chart arguments to GRAPH, and each type needs its own"
	errWidgetUpdate    = "give a title, a position, chart arguments, or several of them; the position is changed as a whole"
	errWidgetChartOnly = "chart arguments are only for a chart widget (GRAPH) whose object is known; the type of a " +
		"widget cannot change"
	errWidgetUpdateObject = "object_id cannot be given on an update: the chart keeps the object of the widget"
	errWidgetTabGrid      = "the tab is not a grid tab, so widgets cannot be placed in it by position"
	errWidgetTabFull      = "this dashboard tab already holds the most widgets that can be read back"
	errWidgetViewTable    = "a table widget needs a view of its own: a custom table view of the whole workspace; standard " +
		"views, index views, personal views, and widget views are refused"
)

var widgetStatusTexts = provider.StatusTexts{
	Subject:    "Twenty",
	Auth:       "Twenty rejected the API key",
	Permission: "the workspace role of this API key may not read dashboard layouts; check the role of the API key in Twenty",
	NotFound:   "this Twenty workspace does not hold this dashboard widget",
}

var widgetTabStatusTexts = provider.StatusTexts{
	Subject:    "Twenty",
	Auth:       "Twenty rejected the API key",
	Permission: "the workspace role of this API key may not read dashboard layouts; check the role of the API key in Twenty",
	NotFound:   "this Twenty workspace does not hold this dashboard tab",
}

var pageLayoutWidgetUpdateRisk = capability.Risk{
	Effect: capability.EffectUpdate, Idempotency: capability.IdempotencyIdempotent,
	Confirmation: capability.ConfirmationRequired, OpenWorld: true, DataSensitivity: layoutDataSensitivity,
}

const (
	widgetGridPositionSchema = `{"type":"object","properties":{"row":{"type":"integer","minimum":0,"maximum":99},` +
		`"column":{"type":"integer","minimum":0,"maximum":11},"row_span":{"type":"integer","minimum":1,"maximum":100},` +
		`"column_span":{"type":"integer","minimum":1,"maximum":12}},` +
		`"required":["row","column","row_span","column_span"],"additionalProperties":false}`

	widgetResultSchema = `{"type":"object","properties":{"id":{"type":"string"},"tab_id":{"type":"string"},` +
		`"type":{"type":"string"},"title":{"type":"string"},"position":{"type":"object","properties":{` +
		widgetPositionProps + `},"additionalProperties":false},"chart_type":{"type":"string"}},"required":["id","tab_id","type","title"],` +
		`"additionalProperties":false}`

	widgetWriteNote = "The change is visible to all members of the workspace. Needs the Twenty permission \"Layouts\" " +
		"and a connection without object targets, and is offered only by a connection whose tools list names it. " +
		"Sent once; after an unclear result read the layout before repeating. Titles are untrusted workspace data. " +
		"The position is a place in the 12-column grid of a grid tab"
)

var widgetPositionArgument = capability.Argument{Name: "position", Required: true, Description: "Place in the grid: row " +
	"0 through 99, column 0 through 11, row_span 1 through 100, column_span 1 through 12, all integers, column + " +
	"column_span at most 12 and row + row_span at most 100"}

var pagelayoutwidgetsUpdate = capability.Descriptor{
	ID: Provider + ".page-layout-widgets.update", Version: 1, Title: "Update a widget of a Twenty CRM dashboard",
	Description: "Change the title, the position, the chart, or any of them for one widget of a dashboard layout of the " +
		"Twenty workspace of a connection; nothing else changes, and the position is changed as a whole. Widget, tab, " +
		"and layout are read first; the layout must be a live dashboard layout. The chart arguments are only for a " +
		"chart widget (GRAPH) and replace its whole chart configuration: give chart_type, aggregate field and " +
		"operation, and everything else the chart should keep, as on twenty-crm.page-layout-widgets.create; the object " +
		"stays the one of the widget, whose schema is read first and needs the Twenty permission \"Data model\" too. " +
		"The type of a widget cannot change. " + widgetWriteNote,
	Tags:     []string{"twentycrm", "dashboards", "pagelayoutwidgets", "update"},
	Risk:     pageLayoutWidgetUpdateRisk,
	Provider: Provider, RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"id":` + uuidSchema + `,"title":{"type":"string",` +
		`"minLength":1,"maxLength":100},"position":` + widgetGridPositionSchema + `,` + chartUpdateInputProperties +
		`},"required":["id"],"minProperties":2,"additionalProperties":false}`),
	OutputSchema: json.RawMessage(widgetResultSchema),
	Arguments: append([]capability.Argument{
		{Name: "id", Required: true, Description: "UUID of the widget, as returned by twenty-crm.page-layouts.get"},
		{Name: "title", Description: "New title, 1 through 100 characters, without control characters"},
		{Name: "position", Description: "New place in the grid, all four members together: row 0 through 99, column " +
			"0 through 11, row_span 1 through 100, column_span 1 through 12, integers; column + column_span at most " +
			"12 and row + row_span at most 100"},
	}, chartUpdateArguments...),
	Fields: []capability.Field{
		{Name: "id", Description: "The widget"},
		{Name: "tab_id", Description: "The dashboard tab that holds the widget"},
		{Name: "title", Description: "Title of the widget, untrusted data"},
		{Name: "chart_type", Description: "Type of a chart widget"},
	},
	Examples: []capability.Example{{Description: "Rename a widget",
		Arguments: json.RawMessage(`{"id":"123e4567-e89b-42d3-a456-426614174000","title":"Notes"}`)},
		{Description: "Turn a chart into a pie chart of the number of records per stage",
			Arguments: json.RawMessage(`{"id":"123e4567-e89b-42d3-a456-426614174000","chart_type":"PIE_CHART",` +
				`"aggregate_field_id":"123e4567-e89b-42d3-a456-426614174002","aggregate_operation":"COUNT",` +
				`"group_by_field_id":"123e4567-e89b-42d3-a456-426614174003"}`)}},
}

// DashboardWidgetResult is the widget as the widget tools report it. It never carries content or configuration.
type DashboardWidgetResult struct {
	ID       string          `json:"id"`
	TabID    string          `json:"tab_id"`
	Type     string          `json:"type"`
	Title    string          `json:"title"`
	Position *WidgetPosition `json:"position,omitempty"`
	// ChartType is set only for a chart widget.
	ChartType string `json:"chart_type,omitempty"`
	// Ignored is set only by page-layout-widgets.create.
	Ignored []string `json:"ignored,omitempty"`
}

type widgetRichTextConfiguration struct {
	ConfigurationType string `json:"configurationType"`
	Body              struct {
		Markdown string `json:"markdown"`
	} `json:"body"`
}

type widgetTableConfiguration struct {
	ConfigurationType string `json:"configurationType"`
	ViewID            string `json:"viewId"`
}

// pageLayoutWidgetPatch is the whole body of a widget update: title, position, and the chart configuration.
// Twenty replaces the configuration as a whole, so it is built from the chart arguments alone and never merged.
type pageLayoutWidgetPatch struct {
	Title         *string             `json:"title,omitempty"`
	Position      *widgetGridPosition `json:"position,omitempty"`
	Configuration *chartConfiguration `json:"configuration,omitempty"`
	// chart holds the checked-to-be-given chart arguments until the object schema of the widget is read.
	chart *chartArgs
}

// pageLayoutWidgetWire is the positive projection of Twenty's widget: creator, application, and overrides are never
// decoded, and of the configuration only its type.
type pageLayoutWidgetWire struct {
	ID               string          `json:"id"`
	PageLayoutTabID  string          `json:"pageLayoutTabId"`
	Title            *string         `json:"title"`
	Type             string          `json:"type"`
	ObjectMetadataID *string         `json:"objectMetadataId"`
	Position         json.RawMessage `json:"position"`
	Configuration    json.RawMessage `json:"configuration"`
	DeletedAt        *string         `json:"deletedAt"`
}

// wantedWidget is what an answer has to confirm.
type wantedWidget struct {
	id       string
	tabID    string
	typ      string
	title    *string
	objectID string
	position *widgetGridPosition
	// chartType is the configuration type a chart answer has to carry.
	chartType string
}

// dashboardTabTarget is a live tab of a live dashboard layout.
type dashboardTabTarget struct {
	layoutMode string
	title      string
	layoutID   string
	widgets    []json.RawMessage
}

// notFoundLike turns the not-found outcome of a deeper read into the one the caller named, so that a hidden
// element reads exactly like an unknown one.
func notFoundLike(op string, err error, texts provider.StatusTexts) error {
	var failure *provider.Error
	if errors.As(err, &failure) && failure.Class == provider.ClassNotFound {
		hidden := provider.ClassifyStatus(op, http.StatusNotFound, texts)
		hidden.Original = failure.Original
		return hidden
	}
	return err
}

// readDashboardTab reads the tab, then its layout, which must be a live dashboard layout. Everything that is
// not a live tab of such a layout answers through texts as an unknown element.
func (c *Client) readDashboardTab(ctx context.Context, op, tabID string, texts provider.StatusTexts) (*dashboardTabTarget, error) {
	if !validUUID(tabID) {
		return nil, invalidRequest("the tab id must be a UUID")
	}
	var body json.RawMessage
	if err := c.getWith(ctx, op, pageLayoutTabsPath+"/"+url.PathEscape(tabID), nil, pageLayoutResponseBytes, &body,
		texts); err != nil {
		return nil, err
	}
	entity, err := unwrapMeta(op, body, "pageLayoutTab")
	if err != nil {
		return nil, err
	}
	var tab pageLayoutTabWire
	if json.Unmarshal(entity, &tab) != nil || !equalUUID(tab.ID, tabID) || !validUUID(tab.PageLayoutID) {
		return nil, provider.InvalidResponse(op, "Twenty answered with a different dashboard tab than the requested one")
	}
	if tab.DeletedAt != nil {
		return nil, provider.ClassifyStatus(op, http.StatusNotFound, texts)
	}
	layout, err := c.readDashboardLayout(ctx, op, tab.PageLayoutID)
	if err != nil {
		return nil, notFoundLike(op, err, texts)
	}
	tabs, ok := rawItems(layout.Tabs)
	if !ok || len(tabs) > dashboardTabsMax {
		return nil, provider.InvalidResponse(op, "Twenty returned an unusable or oversized dashboard layout")
	}
	for _, item := range tabs {
		var entry struct {
			ID         string          `json:"id"`
			LayoutMode *string         `json:"layoutMode"`
			DeletedAt  *string         `json:"deletedAt"`
			Widgets    json.RawMessage `json:"widgets"`
		}
		if json.Unmarshal(item, &entry) != nil || !equalUUID(entry.ID, tabID) {
			continue
		}
		widgets, ok := rawItems(entry.Widgets)
		if entry.DeletedAt != nil || !ok {
			break
		}
		return &dashboardTabTarget{layoutMode: deref(entry.LayoutMode), title: tab.Title, layoutID: tab.PageLayoutID,
			widgets: widgets}, nil
	}
	return nil, provider.ClassifyStatus(op, http.StatusNotFound, texts)
}

func (t *dashboardTabTarget) holds(widgetID string) bool {
	for _, item := range t.widgets {
		var entry struct {
			ID        string  `json:"id"`
			DeletedAt *string `json:"deletedAt"`
		}
		if json.Unmarshal(item, &entry) == nil && equalUUID(entry.ID, widgetID) && entry.DeletedAt == nil {
			return true
		}
	}
	return false
}

// readTableView reads the view of a table widget. Only a custom table view of the whole workspace passes; its
// object becomes the object of the widget.
func (c *Client) readTableView(ctx context.Context, op, id string) (string, error) {
	record, err := c.readView(ctx, op, id, viewStatusTexts)
	if err != nil {
		return "", err
	}
	if !validUUID(record.ObjectMetadataID) {
		return "", provider.InvalidResponse(op, "Twenty answered with a different view than the requested one")
	}
	if record.DeletedAt != nil {
		return "", provider.ClassifyStatus(op, http.StatusNotFound, viewStatusTexts)
	}
	if record.Type != "TABLE" || !isTrue(record.IsCustom) || (record.Key != nil && *record.Key != "") {
		return "", invalidRequest(errWidgetViewTable)
	}
	return record.ObjectMetadataID, nil
}

func parseWidgetAnswer(op string, raw json.RawMessage, want wantedWidget) (*DashboardWidgetResult, error) {
	var wire pageLayoutWidgetWire
	if json.Unmarshal(raw, &wire) != nil || !validUUID(wire.ID) || !validUUID(wire.PageLayoutTabID) {
		return nil, provider.InvalidResponse(op, "Twenty returned an unusable dashboard widget")
	}
	different := (want.id != "" && !equalUUID(wire.ID, want.id)) || !equalUUID(wire.PageLayoutTabID, want.tabID) ||
		wire.Type != want.typ || wire.DeletedAt != nil || (want.title != nil && deref(wire.Title) != *want.title) ||
		(want.position != nil && !samePosition(wire.Position, want.position))
	if !different && want.objectID != "" {
		different = wire.ObjectMetadataID == nil || !equalUUID(*wire.ObjectMetadataID, want.objectID)
	}
	chartType := chartConfigurationType(wire.Configuration)
	if want.chartType != "" && chartType != want.chartType {
		different = true
	}
	if different {
		return nil, provider.InvalidResponse(op, "Twenty answered with a different dashboard widget than the requested one")
	}
	return &DashboardWidgetResult{ID: wire.ID, TabID: wire.PageLayoutTabID, Type: enumToken(widgetTypes, wire.Type),
		Title: metaText(wire.Title, metaNameMax), Position: projectWidgetPosition(wire.Position), ChartType: chartType}, nil
}

func mapLayoutWritePermission(err error) error {
	var failure *provider.Error
	if errors.As(err, &failure) && failure.Class == provider.ClassPermission {
		failure.Message = errPageLayoutWritePermission
	}
	return err
}

// widgetCreateRequest is a checked create: the body plus the view or the chart whose object is read first.
type widgetCreateRequest struct {
	body   pageLayoutWidgetCreate
	viewID string
	chart  *chartArgs
}

// CreatePageLayoutWidget reads the tab, its layout, and for a table the view or for a chart the object schema,
// then sends exactly one POST.
func (c *Client) CreatePageLayoutWidget(ctx context.Context, request widgetCreateRequest) (*DashboardWidgetResult, error) {
	const op = "add dashboard widget"
	body := request.body
	tab, err := c.readDashboardTab(ctx, op, body.PageLayoutTabID, widgetTabStatusTexts)
	if err != nil {
		return nil, err
	}
	if tab.layoutMode != "GRID" {
		return nil, invalidRequest(errWidgetTabGrid)
	}
	if len(tab.widgets) >= dashboardWidgetsMax {
		return nil, invalidRequest(errWidgetTabFull)
	}
	if request.viewID != "" {
		if body.ObjectMetadataID, err = c.readTableView(ctx, op, request.viewID); err != nil {
			return nil, err
		}
	}
	chartType := ""
	if request.chart != nil {
		object, err := c.GetMetaObject(ctx, strings.ToLower(request.chart.ObjectID))
		if err != nil {
			return nil, err
		}
		if !isTrue(object.IsActive) || isTrue(object.IsSystem) {
			return nil, invalidRequest(errChartObject)
		}
		configuration, err := buildChartConfiguration(object, *request.chart)
		if err != nil {
			return nil, err
		}
		body.Configuration, body.ObjectMetadataID, chartType = configuration, strings.ToLower(object.ID),
			configuration.ConfigurationType
	}
	var answer json.RawMessage
	if err := c.changeWith(ctx, op, pageLayoutWidgetCreateUncertain, http.MethodPost, pageLayoutWidgetsPath, body,
		&answer); err != nil {
		return nil, mapLayoutWritePermission(err)
	}
	widget, err := parseWidgetAnswer(op, answer, wantedWidget{tabID: body.PageLayoutTabID, typ: body.Type,
		title: &body.Title, objectID: body.ObjectMetadataID, position: &body.Position, chartType: chartType})
	if err != nil {
		return nil, uncertainly(err, pageLayoutWidgetCreateUncertain)
	}
	widget.Ignored = ignoredArguments(body, answer, widgetVersioned)
	return widget, nil
}

// readDashboardWidget reads the widget, its tab, and the layout. Everything that is not a live widget of a live
// tab of a live dashboard layout answers as an unknown widget.
func (c *Client) readDashboardWidget(ctx context.Context, op, id string) (*pageLayoutWidgetWire, *dashboardTabTarget, error) {
	if !validUUID(id) {
		return nil, nil, invalidRequest("the widget id must be a UUID")
	}
	var current json.RawMessage
	if err := c.getWith(ctx, op, pageLayoutWidgetsPath+"/"+url.PathEscape(id), nil, pageLayoutResponseBytes, &current,
		widgetStatusTexts); err != nil {
		return nil, nil, err
	}
	entity, err := unwrapMeta(op, current, "pageLayoutWidget")
	if err != nil {
		return nil, nil, err
	}
	var wire pageLayoutWidgetWire
	if json.Unmarshal(entity, &wire) != nil || !equalUUID(wire.ID, id) || !validUUID(wire.PageLayoutTabID) {
		return nil, nil, provider.InvalidResponse(op, "Twenty answered with a different dashboard widget than the requested one")
	}
	if wire.DeletedAt != nil {
		return nil, nil, provider.ClassifyStatus(op, http.StatusNotFound, widgetStatusTexts)
	}
	tab, err := c.readDashboardTab(ctx, op, wire.PageLayoutTabID, widgetStatusTexts)
	if err != nil {
		return nil, nil, err
	}
	if !tab.holds(id) {
		return nil, nil, provider.ClassifyStatus(op, http.StatusNotFound, widgetStatusTexts)
	}
	return &wire, tab, nil
}

// UpdatePageLayoutWidget reads the widget, its tab, and the layout, for a chart also the object schema of the
// widget, then sends exactly one PATCH.
func (c *Client) UpdatePageLayoutWidget(ctx context.Context, id string, patch pageLayoutWidgetPatch) (*DashboardWidgetResult, error) {
	const op = "update dashboard widget"
	wire, tab, err := c.readDashboardWidget(ctx, op, id)
	if err != nil {
		return nil, err
	}
	path := pageLayoutWidgetsPath + "/" + url.PathEscape(id)
	if patch.Position != nil && tab.layoutMode != "GRID" {
		return nil, invalidRequest(errWidgetTabGrid)
	}
	want := wantedWidget{id: id, tabID: wire.PageLayoutTabID, typ: wire.Type, title: patch.Title, position: patch.Position}
	if patch.chart != nil {
		if wire.Type != widgetTypeGraph || wire.ObjectMetadataID == nil || !validUUID(*wire.ObjectMetadataID) {
			return nil, invalidRequest(errWidgetChartOnly)
		}
		object, err := c.GetMetaObject(ctx, strings.ToLower(*wire.ObjectMetadataID))
		if err != nil {
			return nil, err
		}
		if !equalUUID(object.ID, *wire.ObjectMetadataID) || !isTrue(object.IsActive) || isTrue(object.IsSystem) {
			return nil, invalidRequest(errChartObject)
		}
		if patch.Configuration, err = buildChartConfiguration(object, *patch.chart); err != nil {
			return nil, err
		}
		want.objectID, want.chartType = strings.ToLower(object.ID), patch.Configuration.ConfigurationType
	}
	var answer json.RawMessage
	if err := c.changeWith(ctx, op, pageLayoutWidgetUpdateUncertain, http.MethodPatch, path, patch, &answer); err != nil {
		return nil, mapLayoutWritePermission(err)
	}
	updated, err := parseWidgetAnswer(op, answer, want)
	if err != nil {
		return nil, uncertainly(err, pageLayoutWidgetUpdateUncertain)
	}
	return updated, nil
}

func invokePageLayoutWidgetsUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	if err := requireWorkspaceScope(resolved); err != nil {
		return nil, err
	}
	var args struct {
		ID       string              `json:"id"`
		Title    *string             `json:"title"`
		Position *widgetPositionArgs `json:"position"`
		chartArgs
	}
	if json.Unmarshal(raw, &args) != nil {
		return nil, providerError("update dashboard widget", "the validated arguments could not be read")
	}
	if !validUUID(args.ID) {
		return nil, invalidRequest("id must be a UUID")
	}
	if args.Title == nil && args.Position == nil && !args.given() {
		return nil, invalidRequest(errWidgetUpdate)
	}
	if args.ObjectID != "" {
		return nil, invalidRequest(errWidgetUpdateObject)
	}
	var patch pageLayoutWidgetPatch
	if args.given() {
		if args.ChartType == "" {
			return nil, invalidRequest(errChartShape)
		}
		patch.chart = &args.chartArgs
	}
	if args.Title != nil {
		title, ok := widgetTitle(*args.Title)
		if !ok {
			return nil, invalidRequest(errWidgetTitle)
		}
		patch.Title = &title
	}
	if args.Position != nil {
		position, ok := gridPosition(args.Position)
		if !ok {
			return nil, invalidRequest(errWidgetPosition)
		}
		patch.Position = position
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.UpdatePageLayoutWidget(ctx, strings.ToLower(args.ID), patch)
}

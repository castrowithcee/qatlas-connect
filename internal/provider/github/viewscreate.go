package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// A plain view is created with createProjectV2View. Grouping, sorting, and board columns exist only in
// GitHub's REST route ("Create a view for an organization-owned project" and its user-owned twin,
// https://docs.github.com/en/rest/projects/views), which takes the numeric identifiers of fields and, for a
// user, of the user. A create that names one of them sends that one request instead, filter included.

// Bounds of the arrangement of a new view: GitHub groups and splits into columns by one field.
const (
	maxViewGroups = 1
	maxViewSorts  = 20
)

const (
	viewGroupSchema = `{"type":"array","minItems":1,"maxItems":1,"items":` + fieldNameSchema + `}`
	viewSortSchema  = `{"type":"array","minItems":1,"maxItems":20,"items":{"type":"object","properties":{` +
		`"field":` + fieldNameSchema + `,"direction":{"type":"string","enum":["asc","desc"]}},` +
		`"required":["field","direction"],"additionalProperties":false}}`
)

var viewsCreate = capability.Descriptor{
	ID:      Provider + ".project-views.create",
	Version: 1,
	Title:   "Create a GitHub project view",
	Description: "Create one table, board, or roadmap view with its visible fields, filter, grouping, board " +
		"columns, and sorting in a GitHub project a connection allows; a repeated call creates a second view",
	Tags:     []string{"github", "projects", "views", "create", "planning"},
	Risk:     changeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"name":` + fieldNameSchema + `,` +
		`"layout":` + layoutSchema + `,"fields":` + visibleFieldsSchema + `,"filter":` + viewFilterSchema + `,` +
		`"group_by":` + viewGroupSchema + `,"column_by":` + viewGroupSchema + `,"sort_by":` + viewSortSchema + `},` +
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
			"status:Todo label:bug, at most 512 characters"},
		{Name: "group_by", Description: "Name of the one field to group the items by, as a list of one"},
		{Name: "column_by", Description: "Name of the one field that forms the columns of a board, as a list of " +
			"one; refused for another layout"},
		{Name: "sort_by", Description: "Sorting as a list of field (name) and direction (asc or desc), applied " +
			"in order, at most 20"},
	},
	Fields: []capability.Field{changedView,
		{Name: "complete", Description: "False when the view was created but a requested setting was not set"},
		{Name: "error", Description: "What was not set, or may not have been; the view exists either way"}},
	Examples: []capability.Example{{
		Description: "Create a board of the open bugs",
		Arguments: json.RawMessage(`{"name":"Bugs","layout":"board","fields":["Assignees","Priority"],` +
			`"filter":"label:bug -status:Done"}`),
	}, {
		Description: "Create a board with its columns and sorting",
		Arguments: json.RawMessage(`{"name":"Sprint","layout":"board","column_by":["Status"],` +
			`"sort_by":[{"field":"Priority","direction":"asc"}]}`),
	}},
}

// ViewSpec is a new view; nil fields take GitHub's default selection.
type ViewSpec struct {
	Name   string    `json:"name"`
	Layout string    `json:"layout"`
	Fields *[]string `json:"fields"`
	Filter *string   `json:"filter"`
	// GroupBy, ColumnBy, and SortBy name fields as github.project-views.list reports them.
	GroupBy  []string   `json:"group_by"`
	ColumnBy []string   `json:"column_by"`
	SortBy   []ViewSort `json:"sort_by"`
}

// arranged reports whether the view asks for grouping, board columns, or sorting.
func (spec ViewSpec) arranged() bool {
	return len(spec.GroupBy) > 0 || len(spec.ColumnBy) > 0 || len(spec.SortBy) > 0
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
	if err := spec.checkArrangement(); err != nil {
		return err
	}
	return checkVisibleFields(spec.Layout, spec.Fields)
}

func (spec ViewSpec) checkArrangement() error {
	if err := checkNames("group_by", spec.GroupBy, maxViewGroups); err != nil {
		return err
	}
	if err := checkNames("column_by", spec.ColumnBy, maxViewGroups); err != nil {
		return err
	}
	if len(spec.ColumnBy) > 0 && spec.Layout != "board" {
		return invalidRequest("column_by forms the columns of a board; set layout to board or omit it")
	}
	sorted := make([]string, len(spec.SortBy))
	for i, entry := range spec.SortBy {
		if entry.Direction != "asc" && entry.Direction != "desc" {
			return invalidRequest("sort_by direction must be asc or desc")
		}
		sorted[i] = entry.Field
	}
	return checkNames("sort_by", sorted, maxViewSorts)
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
	info, _, err := c.resolve(ctx, op, planningRequest{fields: spec.Fields != nil || spec.arranged()})
	if err != nil {
		return nil, err
	}
	if spec.arranged() {
		return c.createArrangedView(ctx, op, info, spec)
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

// restViewJSON is one view as the REST route answers it; fields are named by their numeric identifiers.
type restViewJSON struct {
	ID              int64   `json:"id"`
	NodeID          string  `json:"node_id"`
	Number          int     `json:"number"`
	Name            string  `json:"name"`
	Layout          string  `json:"layout"`
	Filter          *string `json:"filter"`
	CreatedAt       *string `json:"created_at"`
	UpdatedAt       *string `json:"updated_at"`
	VisibleFields   []int64 `json:"visible_fields"`
	SortBy          [][]any `json:"sort_by"`
	GroupBy         []int64 `json:"group_by"`
	VerticalGroupBy []int64 `json:"vertical_group_by"`
}

// databaseIDs resolves field names to the numeric identifiers the REST route takes, in the given order.
func (info *projectInfo) databaseIDs(op, argument string, names []string) ([]int64, error) {
	ids := make([]int64, len(names))
	for i, name := range names {
		field, err := info.named("a name in "+argument, name)
		if err != nil {
			return nil, err
		}
		if field.DatabaseID == nil {
			return nil, invalidResponse(op, false)
		}
		ids[i] = *field.DatabaseID
	}
	return ids, nil
}

// restViewBody is the body of the REST create. Every name is resolved before anything else is sent.
func (info *projectInfo) restViewBody(op string, spec ViewSpec) (map[string]any, error) {
	body := map[string]any{"name": spec.Name, "layout": spec.Layout}
	if spec.Filter != nil && *spec.Filter != "" {
		body["filter"] = *spec.Filter
	}
	var visible []string
	if spec.Fields != nil {
		visible = *spec.Fields
	}
	sorted := make([]string, len(spec.SortBy))
	for i, entry := range spec.SortBy {
		sorted[i] = entry.Field
	}
	for _, setting := range []struct {
		key, argument string
		names         []string
		set           bool
	}{
		{"visible_fields", "fields", visible, spec.Fields != nil},
		{"group_by", "group_by", spec.GroupBy, len(spec.GroupBy) > 0},
		{"vertical_group_by", "column_by", spec.ColumnBy, len(spec.ColumnBy) > 0},
		{"sort_by", "sort_by", sorted, len(sorted) > 0},
	} {
		if !setting.set {
			continue
		}
		ids, err := info.databaseIDs(op, setting.argument, setting.names)
		if err != nil {
			return nil, err
		}
		if setting.key != "sort_by" {
			body[setting.key] = ids
			continue
		}
		tuples := make([][]any, len(ids))
		for i, id := range ids {
			tuples[i] = []any{id, spec.SortBy[i].Direction}
		}
		body[setting.key] = tuples
	}
	return body, nil
}

// viewsPath is the REST route of the views of the bound project. A user is addressed by its numeric id.
func (c *Client) viewsPath(ctx context.Context, op string) (string, error) {
	owner := "/orgs/" + url.PathEscape(c.target.owner)
	if c.target.scope == "users" {
		var answer struct {
			Owner *struct {
				DatabaseID int64 `json:"databaseId"`
			} `json:"owner"`
		}
		if err := c.graphql(ctx, op, `query($owner:String!){owner:user(login:$owner){databaseId}}`,
			map[string]any{"owner": c.target.owner}, &answer); err != nil {
			return "", err
		}
		if answer.Owner == nil || answer.Owner.DatabaseID < 1 {
			return "", notFound(op, subject{in: c.target})
		}
		owner = "/users/" + strconv.FormatInt(answer.Owner.DatabaseID, 10)
	}
	return owner + "/projectsV2/" + strconv.Itoa(c.target.number) + "/views", nil
}

// createArrangedView creates a view with grouping, board columns, or sorting in one REST request.
func (c *Client) createArrangedView(ctx context.Context, op string, info *projectInfo,
	spec ViewSpec) (*CreatedView, error) {
	body, err := info.restViewBody(op, spec)
	if err != nil {
		return nil, err
	}
	path, err := c.viewsPath(ctx, op)
	if err != nil {
		return nil, err
	}
	var answer restViewJSON
	if err := c.restChange(ctx, op, http.MethodPost, path, body, &answer); err != nil {
		return nil, err
	}
	if answer.NodeID == "" || answer.Number < 1 {
		return nil, invalidResponse(op, true)
	}
	result := &CreatedView{View: info.restView(answer), Complete: true}
	if missing := unsetSettings(body, answer); len(missing) > 0 {
		result.Complete, result.Error = false, "the view was created, but GitHub did not set "+
			strings.Join(missing, ", ")+"; set it in GitHub instead of creating the view again"
	}
	return result, nil
}

// unsetSettings names the requested settings the answer does not show as set.
func unsetSettings(body map[string]any, answer restViewJSON) []string {
	var missing []string
	if want, ok := body["filter"]; ok && (answer.Filter == nil || *answer.Filter != want) {
		missing = append(missing, "filter")
	}
	for _, setting := range []struct {
		key, argument string
		got           []int64
	}{{"group_by", "group_by", answer.GroupBy}, {"vertical_group_by", "column_by", answer.VerticalGroupBy}} {
		if want, ok := body[setting.key].([]int64); ok && !slices.Equal(want, setting.got) {
			missing = append(missing, setting.argument)
		}
	}
	if want, ok := body["sort_by"].([][]any); ok && !slices.EqualFunc(want, answer.SortBy, sameSort) {
		missing = append(missing, "sort_by")
	}
	return missing
}

// sameSort compares a sent sort entry with an answered one, whose numbers may arrive as floats or strings.
func sameSort(want, got []any) bool {
	number := func(value any) string {
		if f, ok := value.(float64); ok {
			return strconv.FormatFloat(f, 'f', -1, 64)
		}
		return fmt.Sprint(value)
	}
	return len(got) == 2 && number(want[0]) == number(got[0]) && strings.EqualFold(number(want[1]), number(got[1]))
}

// restView is the Qatlas view of a REST answer, with its fields named as the list names them.
func (info *projectInfo) restView(answer restViewJSON) ProjectView {
	byID := map[int64]fieldJSON{}
	for _, field := range info.ordered {
		if field.DatabaseID != nil {
			byID[*field.DatabaseID] = field
		}
	}
	named := func(ids []int64) (list namedFieldsJSON) {
		for _, id := range ids {
			if field, ok := byID[id]; ok {
				list.Nodes = append(list.Nodes, struct {
					ID   *string `json:"id"`
					Name string  `json:"name"`
				}{&field.ID, field.Name})
			}
		}
		return list
	}
	full := gqlBigInt(strconv.FormatInt(answer.ID, 10))
	view := viewJSON{ID: answer.NodeID, FullDatabaseID: &full, Number: answer.Number, Name: answer.Name,
		Layout: answer.Layout, Filter: answer.Filter, CreatedAt: answer.CreatedAt, UpdatedAt: answer.UpdatedAt,
		Fields: named(answer.VisibleFields), GroupBy: named(answer.GroupBy), ColumnBy: named(answer.VerticalGroupBy)}
	view.Config.Fields = view.Fields
	out := view.schema()
	for _, entry := range answer.SortBy {
		if len(entry) != 2 {
			continue
		}
		id, _ := entry[0].(float64)
		field, ok := byID[int64(id)]
		direction, _ := entry[1].(string)
		if !ok {
			continue
		}
		out.SortBy = append(out.SortBy, ViewSort{Field: field.Name, Direction: strings.ToLower(direction)})
		upper := strings.ToUpper(direction)
		out.SortByFields = append(out.SortByFields, ViewSortField{Direction: &upper,
			Field: ViewField{ID: &field.ID, Name: &field.Name}})
	}
	return out
}

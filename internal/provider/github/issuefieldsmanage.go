package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// github.issue-fields.create and update manage the issue fields of a user account or an organization, which
// apply to every repository of the owner. Both need the owner as an owner target of the connection. The
// routes below /user act for the account behind the token only, so a users/LOGIN owner must be that account.
// The changes go through REST, since the GraphQL option input carries no id and a change through it would
// replace every option. Before an update the owner's fields are read, which proves that the field is the
// owner's and translates the node ids github.issue-fields.list reports into the numeric ids REST takes.
//
// REST replaces the whole option set on PATCH, and an option sent without its id is a new one, so an update
// must name every existing option by id or name it for removal. Field and option names and descriptions are
// untrusted data.
//
// https://docs.github.com/en/rest/users/issue-fields and https://docs.github.com/en/rest/orgs/issue-fields

const (
	issueFieldNameLimit        = 255
	issueFieldDescriptionLimit = 4096
	issueFieldOptionLimit      = 100
	issueFieldPageLimit        = 20
)

var issueFieldColors = []string{"gray", "blue", "green", "yellow", "orange", "red", "pink", "purple"}

const issueFieldsManagePermission = "GitHub refused this token this change of issue fields; it needs the user " +
	"scope on a classic token for a user account, or admin:org and organization administrator rights for an " +
	"organization; GitHub documents no fine-grained permission for it"

type issueFieldOptionArgument struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Color       string  `json:"color"`
}

type issueFieldsManageArguments struct {
	FieldID         string                     `json:"field_id"`
	Name            *string                    `json:"name"`
	DataType        string                     `json:"data_type"`
	Description     *string                    `json:"description"`
	Visibility      *string                    `json:"visibility"`
	Options         []issueFieldOptionArgument `json:"options"`
	RemoveOptionIDs []string                   `json:"remove_option_ids"`
}

func isSelectType(dataType string) bool {
	return dataType == "single_select" || dataType == "multi_select"
}

// check applies the bounds both tools share, again for a direct caller.
func (a *issueFieldsManageArguments) check() error {
	if a.Name != nil && (strings.TrimSpace(*a.Name) == "" || utf8.RuneCountInString(*a.Name) > issueFieldNameLimit) {
		return invalidRequest("name must be 1 to 255 characters")
	}
	if a.Description != nil && utf8.RuneCountInString(*a.Description) > issueFieldDescriptionLimit {
		return invalidRequest("description is too long")
	}
	if a.Visibility != nil && *a.Visibility != "all" && *a.Visibility != "restricted" {
		return invalidRequest("visibility must be all or restricted")
	}
	return checkIssueFieldOptions(a.Options)
}

func checkIssueFieldOptions(options []issueFieldOptionArgument) error {
	if len(options) > issueFieldOptionLimit {
		return invalidRequest("options holds too many entries")
	}
	for _, option := range options {
		if strings.TrimSpace(option.Name) == "" {
			return invalidRequest("each option needs a name")
		}
		if option.Color != "" && !slices.Contains(issueFieldColors, option.Color) {
			return invalidRequest("an option color must be one of " + strings.Join(issueFieldColors, ", "))
		}
		if option.ID == "" && option.Color == "" {
			return invalidRequest("a new option needs a color")
		}
	}
	return nil
}

func (a *issueFieldsManageArguments) checkCreate() error {
	if a.Name == nil {
		return invalidRequest("name is required")
	}
	if !slices.Contains([]string{"text", "number", "date", "single_select", "multi_select"}, a.DataType) {
		return invalidRequest("data_type must be text, number, date, single_select, or multi_select")
	}
	if isSelectType(a.DataType) != (len(a.Options) > 0) {
		return invalidRequest("options are required for a select field and not allowed for any other")
	}
	if slices.ContainsFunc(a.Options, func(o issueFieldOptionArgument) bool { return o.ID != "" }) {
		return invalidRequest("an option of a new field takes no id")
	}
	return a.check()
}

func (a *issueFieldsManageArguments) checkUpdate() error {
	if strings.TrimSpace(a.FieldID) == "" {
		return invalidRequest("field_id is required")
	}
	if a.Name == nil && a.Description == nil && a.Visibility == nil && a.Options == nil {
		return invalidRequest("name, description, visibility, or options is required")
	}
	if len(a.RemoveOptionIDs) > 0 && len(a.Options) == 0 {
		return invalidRequest("remove_option_ids needs options with every option that stays")
	}
	return a.check()
}

// body is the request body of the members the call named; options is added by the caller.
func (a *issueFieldsManageArguments) body() map[string]any {
	body := map[string]any{}
	if a.Name != nil {
		body["name"] = *a.Name
	}
	if a.Description != nil {
		body["description"] = *a.Description
	}
	if a.Visibility != nil {
		body["visibility"] = *a.Visibility
	}
	return body
}

func (a *issueFieldsManageArguments) createBody() map[string]any {
	body := a.body()
	body["data_type"] = a.DataType
	if len(a.Options) == 0 {
		return body
	}
	options := make([]map[string]any, len(a.Options))
	for i, option := range a.Options {
		options[i] = map[string]any{"name": option.Name, "color": option.Color, "priority": i + 1}
		if option.Description != nil {
			options[i]["description"] = *option.Description
		}
	}
	body["options"] = options
	return body
}

// number is the numeric id REST names the option by; fullDatabaseId first, since databaseId is 32 bit.
func (o issueFieldOptionJSON) number() (int64, bool) {
	if text := o.FullDatabaseID.text(); text != nil {
		number, err := strconv.ParseInt(*text, 10, 64)
		return number, err == nil
	}
	if o.DatabaseID == nil {
		return 0, false
	}
	return *o.DatabaseID, true
}

// replacementOptions builds the whole option set of a PATCH from the options read from GitHub: every existing
// option must be kept by its id or named for removal, so none is ever dropped or recreated silently.
func (a *issueFieldsManageArguments) replacementOptions(op string, field issueFieldNodeJSON) ([]map[string]any,
	error) {
	if !isSelectType(strings.ToLower(field.DataType)) {
		return nil, invalidRequest("this field is not a select field and takes no options")
	}
	existing := map[string]issueFieldOptionJSON{}
	for _, option := range field.Options {
		existing[option.ID] = option
	}
	named := map[string]bool{}
	claim := func(id string) error {
		if _, ok := existing[id]; !ok || named[id] {
			return invalidRequest("options and remove_option_ids must name distinct option ids of this field, " +
				"as github.issue-fields.list reports them")
		}
		named[id] = true
		return nil
	}
	for _, id := range a.RemoveOptionIDs {
		if err := claim(id); err != nil {
			return nil, err
		}
	}
	result := make([]map[string]any, len(a.Options))
	for i, option := range a.Options {
		entry := map[string]any{"name": option.Name, "color": option.Color, "priority": i + 1}
		if option.ID != "" {
			if err := claim(option.ID); err != nil {
				return nil, err
			}
			old := existing[option.ID]
			number, ok := old.number()
			if !ok {
				return nil, invalidResponse(op, false)
			}
			entry["id"] = number
			if option.Color == "" {
				entry["color"] = strings.ToLower(old.Color)
			}
			if old.Description != nil {
				entry["description"] = *old.Description
			}
		}
		if option.Description != nil {
			entry["description"] = *option.Description
		}
		result[i] = entry
	}
	if len(named) != len(existing) {
		return nil, invalidRequest(strconv.Itoa(len(existing)-len(named)) + " existing options are neither in " +
			"options with their id nor in remove_option_ids; read github.issue-fields.list and name each one")
	}
	return result, nil
}

// ownedIssueField reads every issue field of the bound owner and returns the one with the node id.
func (c *Client) ownedIssueField(ctx context.Context, op, id string) (issueFieldNodeJSON, error) {
	after := ""
	for range issueFieldPageLimit {
		connection, err := c.issueFieldsPage(ctx, op, maxLimit, after)
		if err != nil {
			return issueFieldNodeJSON{}, err
		}
		for _, node := range connection.Nodes {
			if node.ID == id {
				return node, nil
			}
		}
		if !connection.PageInfo.HasNextPage {
			if after == "" && len(connection.Nodes) == 0 && c.target.scope == "orgs" {
				if err := c.hiddenIssueFields(ctx, op); err != nil {
					return issueFieldNodeJSON{}, err
				}
			}
			break
		}
		if after = connection.PageInfo.EndCursor; after == "" {
			return issueFieldNodeJSON{}, invalidResponse(op, false)
		}
	}
	return issueFieldNodeJSON{}, invalidRequest("field_id is not an issue field of this owner; take it from " +
		"github.issue-fields.list")
}

// openIssueFieldsOwner opens the client for the owner and proves that a users/LOGIN owner is the account
// behind the token, since the /user routes act on that account whatever the call names.
func openIssueFieldsOwner(ctx context.Context, op string, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, owner target) (*Client, string, error) {
	client, err := openAt(ctx, resolved, secrets, red, owner)
	if err != nil {
		return nil, "", err
	}
	if owner.scope == "orgs" {
		return client, "/orgs/" + url.PathEscape(owner.owner) + "/issue-fields", nil
	}
	account, err := client.getAccount(ctx)
	if err != nil {
		return nil, "", err
	}
	if !strings.EqualFold(account.Login, owner.owner) {
		return nil, "", invalidRequest("owner is not the account behind this connection's token, so " + op +
			" is refused; pass that account as users/LOGIN")
	}
	return client, "/user/issue-fields", nil
}

type issueFieldRESTJSON struct {
	ID          int64   `json:"id"`
	NodeID      string  `json:"node_id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	DataType    string  `json:"data_type"`
	Visibility  string  `json:"visibility"`
	Options     []struct {
		ID          int64   `json:"id"`
		Name        string  `json:"name"`
		Description *string `json:"description"`
		Color       *string `json:"color"`
		Priority    *int64  `json:"priority"`
	} `json:"options"`
}

// IssueFieldChanged is the field as GitHub answers a create or an update.
type IssueFieldChanged struct {
	ID             string                    `json:"id"`
	FullDatabaseID string                    `json:"full_database_id,omitempty"`
	Name           string                    `json:"name"`
	Description    string                    `json:"description,omitempty"`
	DataType       string                    `json:"data_type"`
	Visibility     string                    `json:"visibility,omitempty"`
	Options        []IssueFieldChangedOption `json:"options,omitempty"`
}

// IssueFieldChangedOption is one option of a changed field; REST names it by number only.
type IssueFieldChangedOption struct {
	DatabaseID  int64  `json:"database_id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Color       string `json:"color,omitempty"`
	Priority    *int64 `json:"priority,omitempty"`
}

func (c *Client) sendIssueField(ctx context.Context, op, method, path string, body any) (*IssueFieldChanged, error) {
	var raw issueFieldRESTJSON
	if err := c.restChange(ctx, op, method, path, body, &raw); err != nil {
		return nil, actionsFailure(err, issueFieldsManagePermission)
	}
	if raw.NodeID == "" || raw.Name == "" {
		return nil, invalidResponse(op, true)
	}
	field := &IssueFieldChanged{ID: raw.NodeID, Name: raw.Name, DataType: raw.DataType, Visibility: raw.Visibility}
	if raw.ID != 0 {
		field.FullDatabaseID = strconv.FormatInt(raw.ID, 10)
	}
	if raw.Description != nil {
		field.Description = *raw.Description
	}
	for _, option := range raw.Options {
		item := IssueFieldChangedOption{DatabaseID: option.ID, Name: option.Name, Priority: option.Priority}
		if option.Description != nil {
			item.Description = *option.Description
		}
		if option.Color != nil {
			item.Color = *option.Color
		}
		field.Options = append(field.Options, item)
	}
	return field, nil
}

func invokeIssueFieldsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "create issue field"
	var a issueFieldsManageArguments
	if err := readArguments(raw, op, &a); err != nil {
		return nil, err
	}
	owner, err := selectOwner(resolved, kindOwner, raw)
	if err != nil {
		return nil, err
	}
	if err := a.checkCreate(); err != nil {
		return nil, err
	}
	client, path, err := openIssueFieldsOwner(ctx, op, resolved, secrets, red, owner)
	if err != nil {
		return nil, err
	}
	return owner.locate(client.sendIssueField(ctx, op, http.MethodPost, path, a.createBody()))
}

func invokeIssueFieldsUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "update issue field"
	var a issueFieldsManageArguments
	if err := readArguments(raw, op, &a); err != nil {
		return nil, err
	}
	owner, err := selectOwner(resolved, kindOwner, raw)
	if err != nil {
		return nil, err
	}
	if err := a.checkUpdate(); err != nil {
		return nil, err
	}
	client, path, err := openIssueFieldsOwner(ctx, op, resolved, secrets, red, owner)
	if err != nil {
		return nil, err
	}
	field, err := client.ownedIssueField(ctx, op, a.FieldID)
	if err != nil {
		return nil, err
	}
	number := field.FullDatabaseID.text()
	if number == nil {
		return nil, invalidResponse(op, false)
	}
	body := a.body()
	if a.Options != nil {
		if body["options"], err = a.replacementOptions(op, field); err != nil {
			return nil, err
		}
	}
	return owner.locate(client.sendIssueField(ctx, op, http.MethodPatch, path+"/"+url.PathEscape(*number), body))
}

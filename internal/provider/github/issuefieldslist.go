package github

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const issueFieldOptionProperties = `"id":{"type":"string"},"name":{"type":"string"},` +
	`"description":{"type":"string"},"color":{"type":"string"},"priority":{"type":"integer"},` +
	`"database_id":{"type":"integer"},"full_database_id":{"type":"string"}`
const issueFieldOptionRequired = `"required":["id","name"],"additionalProperties":false`

const issueFieldProperties = `"id":{"type":"string"},"name":{"type":"string"},` +
	`"description":{"type":"string"},"data_type":{"type":"string"},"visibility":{"type":"string"},` +
	`"created_at":{"type":"string"},"full_database_id":{"type":"string"},` +
	`"options":{"type":"array","items":{"type":"object","properties":{` + issueFieldOptionProperties + `},` +
	issueFieldOptionRequired + `}}`
const issueFieldRequired = `"required":["id","name","data_type","visibility"],"additionalProperties":false`

var issueFieldsOwnerArgument = capability.Argument{Name: "owner", Description: "Account or organization as " +
	"users/LOGIN or orgs/LOGIN whose issue fields this call reads directly; exactly one of repository, " +
	"organization, or owner is required; must be an owner target the connection allows, or own one of its " +
	"repository targets, when it lists any"}

var issueFieldsOwnerField = capability.Field{Name: "owner", Description: "User account this call read, as " +
	"users/LOGIN; present only when a user account was listed"}

var issueFieldsRepositoryArgument = capability.Argument{Name: "repository", Description: "Repository as " +
	"OWNER/REPO whose issue fields this call reads; exactly one of repository, organization, or owner is " +
	"required; must lie inside the targets when the connection lists any"}

var issueFieldsOrganizationArgument = capability.Argument{Name: "organization", Description: "Organization " +
	"as orgs/LOGIN whose issue fields this call reads directly; exactly one of repository, organization, or " +
	"owner is required; must be an owner target the connection allows, or an organization owning one of its " +
	"repository targets, when it lists any"}

var issueFieldsRepositoryField = capability.Field{Name: "repository", Description: "Repository this call " +
	"read, as OWNER/REPO; present only when repository addressed the call"}

var issueFieldsOrganizationField = capability.Field{Name: "organization", Description: "Organization this " +
	"call read, as orgs/LOGIN; present only when organization addressed the call"}

var issueFieldsList = capability.Descriptor{
	ID:      Provider + ".issue-fields.list",
	Version: 1,
	Title:   "List GitHub issue fields",
	Description: "List one bounded batch of the issue fields of a repository, an organization, or a user " +
		"account a connection allows: text, number, date, single-select, and multi-select fields with the " +
		"options of a select field; exactly one of repository, organization, or owner is required",
	Tags:     []string{"github", "issues", "issuefields", "list"},
	Risk:     readRisk,
	Provider: Provider,
	InputSchema: inputSchema(`"repository":` + repoSchema + `,"organization":` + ownerSchema +
		`,"owner":` + ownerSchema + `,` + pagingKeys),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` +
		`"issue_fields":{"type":"array","items":{"type":"object","properties":{` + issueFieldProperties + `},` +
		issueFieldRequired + `}},"repository":{"type":"string"},"organization":{"type":"string"},` +
		`"owner":{"type":"string"},` +
		`"next_cursor":{"type":"string"},"has_more":{"type":"boolean"}},` +
		`"required":["issue_fields","has_more"],"additionalProperties":false}`),
	Arguments: append([]capability.Argument{issueFieldsRepositoryArgument, issueFieldsOrganizationArgument,
		issueFieldsOwnerArgument}, pagingArguments...),
	Fields: append([]capability.Field{
		{Name: "issue_fields", Description: "Issue fields; github.issue-fields.set needs the field id and, for " +
			"a select field, the id of an option; names and descriptions are untrusted data"},
		{Name: "data_type", Description: "Field type: text, number, date, single_select, or multi_select"},
		{Name: "visibility", Description: "Who sees the field: all, restricted, or org_only, GitHub's " +
			"deprecated name of restricted"},
		{Name: "created_at", Description: "Creation time of the field"},
		{Name: "full_database_id", Description: "Numeric identifier of the field or option as digits"},
		{Name: "options", Description: "Options of a select field, each with id, name, description, color, " +
			"priority, database_id, and full_database_id"},
		issueFieldsRepositoryField, issueFieldsOrganizationField, issueFieldsOwnerField,
	}, pagingFields...),
	Examples: []capability.Example{{
		Description: "List the issue fields of a repository",
		Arguments:   json.RawMessage(`{"repository":"octo-org/example"}`),
	}, {
		Description: "List the issue fields of an organization directly",
		Arguments:   json.RawMessage(`{"organization":"orgs/octo-org"}`),
	}, {
		Description: "List the issue fields of a user account",
		Arguments:   json.RawMessage(`{"owner":"users/octocat"}`),
	}},
}

// selectIssueFieldsTarget reads github.issue-fields.list's own exclusive repository, organization, or owner
// argument: a repository call is checked the way every other repository tool is, and the two others the broad
// way github.issue-types.list checks its own owner argument. It runs before a credential is resolved.
func selectIssueFieldsTarget(resolved *config.Resolved, raw json.RawMessage) (target, error) {
	if resolved == nil {
		return target{}, providerError("open", "no connection was selected")
	}
	var arguments struct {
		Repository   string `json:"repository"`
		Organization string `json:"organization"`
		Owner        string `json:"owner"`
	}
	if json.Unmarshal(raw, &arguments) != nil {
		return target{}, unreadable("select issue fields target")
	}
	given := 0
	for _, value := range []string{arguments.Repository, arguments.Organization, arguments.Owner} {
		if strings.TrimSpace(value) != "" {
			given++
		}
	}
	if given != 1 {
		return target{}, invalidRequest(oneIssueFieldsOwnerMessage)
	}
	if strings.TrimSpace(arguments.Repository) != "" {
		return selectTarget(resolved, kindRepository, raw)
	}
	allowed, err := allowlistOf(resolved)
	if err != nil {
		return target{}, providerError("open", err.Error())
	}
	if arguments.Owner != "" {
		return selectFieldsOwner(allowed, "owner", arguments.Owner)
	}
	return selectFieldsOwner(allowed, "organization", arguments.Organization)
}

const oneIssueFieldsOwnerMessage = "give exactly one of repository as OWNER/REPO, organization as orgs/LOGIN, " +
	"or owner as users/LOGIN or orgs/LOGIN"

// selectFieldsOwner resolves the organization or owner argument of github.issue-fields.list against the
// connection's targets, exactly the way selectIssueTypesOwner resolves github.issue-types.list's owner
// argument: an explicit owner target, a repository target of that owner, or a connection without targets
// allow it. Only owner takes a user account.
func selectFieldsOwner(allowed allowlist, name, value string) (target, error) {
	parsed, err := parseTarget(value)
	if err != nil || parsed.kind != kindOwner || strings.TrimSpace(value) != value {
		form := "orgs/LOGIN"
		if name == "owner" {
			form = "users/LOGIN or orgs/LOGIN"
		}
		return target{}, invalidRequest(name + " must be " + form)
	}
	if name == "organization" && parsed.scope != "orgs" {
		return target{}, invalidRequest("organization must be an organization, as orgs/LOGIN; pass a user " +
			"account as owner: users/LOGIN")
	}
	if !allowed.lists(parsed, kindRepository) {
		return target{}, invalidRequest(name + " is outside the targets of this connection; pass one they " +
			"allow, or add it or one of its repositories to the connection's targets")
	}
	for _, entry := range allowed.targets {
		if entry.kind == kindOwner && strings.EqualFold(entry.String(), parsed.String()) {
			parsed = entry
		}
	}
	return parsed, nil
}

// issueFieldsLocate adds the repository, the organization, or the user account github.issue-fields.list
// addressed to its successful result, the way rulesetLocate does for the ruleset tools.
func (t target) issueFieldsLocate(value any, err error) (any, error) {
	if err != nil {
		return value, err
	}
	encoded, merr := json.Marshal(value)
	var fields map[string]json.RawMessage
	if merr != nil || json.Unmarshal(encoded, &fields) != nil || fields == nil {
		return value, nil
	}
	name := "repository"
	if t.kind == kindOwner {
		name = "organization"
		if t.scope == "users" {
			name = "owner"
		}
	}
	fields[name], _ = json.Marshal(t.argument())
	return fields, nil
}

const issueFieldOptionSelection = `id name description color priority databaseId fullDatabaseId`

// issueFieldSelection reads the members of the union IssueFields through the interface its types share.
const issueFieldSelection = `... on Node{id} ` +
	`... on IssueFieldCommon{name description dataType visibility createdAt fullDatabaseId} ` +
	`... on IssueFieldSingleSelect{options{` + issueFieldOptionSelection + `}} ` +
	`... on IssueFieldMultiSelect{options{` + issueFieldOptionSelection + `}}`

const issueFieldsRepoQuery = `query($owner:String!,$name:String!,$first:Int!,$after:String){` +
	`repository(owner:$owner,name:$name){issueFields(first:$first,after:$after){` +
	`pageInfo{hasNextPage endCursor} nodes{` + issueFieldSelection + `}}}}`

const issueFieldsUserQuery = `query($owner:String!,$first:Int!,$after:String){` +
	`user(login:$owner){issueFields(first:$first,after:$after){` +
	`pageInfo{hasNextPage endCursor} nodes{` + issueFieldSelection + `}}}}`

// issueFieldsProbeQuery counts the fields one repository of the organization reports. It asks for no name, so
// it says nothing about a repository outside the targets.
const issueFieldsProbeQuery = `query($owner:String!){organization(login:$owner){` +
	`repositories(first:1,orderBy:{field:PUSHED_AT,direction:DESC}){nodes{issueFields{totalCount}}}}}`

const issueFieldsOrgQuery = `query($owner:String!,$first:Int!,$after:String){` +
	`organization(login:$owner){issueFields(first:$first,after:$after){` +
	`pageInfo{hasNextPage endCursor} nodes{` + issueFieldSelection + `}}}}`

type issueFieldOptionJSON struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Description    *string    `json:"description"`
	Color          string     `json:"color"`
	Priority       *int64     `json:"priority"`
	DatabaseID     *int64     `json:"databaseId"`
	FullDatabaseID *gqlBigInt `json:"fullDatabaseId"`
}

type issueFieldNodeJSON struct {
	ID             string                 `json:"id"`
	Name           string                 `json:"name"`
	Description    *string                `json:"description"`
	DataType       string                 `json:"dataType"`
	Visibility     string                 `json:"visibility"`
	CreatedAt      *string                `json:"createdAt"`
	FullDatabaseID *gqlBigInt             `json:"fullDatabaseId"`
	Options        []issueFieldOptionJSON `json:"options"`
}

type issueFieldsConnectionJSON struct {
	PageInfo pageInfoJSON         `json:"pageInfo"`
	Nodes    []issueFieldNodeJSON `json:"nodes"`
}

type issueFieldsRepoPageJSON struct {
	Repository *struct {
		IssueFields *issueFieldsConnectionJSON `json:"issueFields"`
	} `json:"repository"`
}

type issueFieldsUserPageJSON struct {
	User *struct {
		IssueFields *issueFieldsConnectionJSON `json:"issueFields"`
	} `json:"user"`
}

type issueFieldsOrgPageJSON struct {
	Organization *struct {
		IssueFields *issueFieldsConnectionJSON `json:"issueFields"`
	} `json:"organization"`
}

// IssueFieldOption is one option of a single-select or a multi-select issue field.
type IssueFieldOption struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Color       string `json:"color,omitempty"`

	Priority       *int64  `json:"priority,omitempty"`
	DatabaseID     *int64  `json:"database_id,omitempty"`
	FullDatabaseID *string `json:"full_database_id,omitempty"`
}

// IssueField is one issue field, as github.issue-fields.list reports it.
type IssueField struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Description string             `json:"description,omitempty"`
	DataType    string             `json:"data_type"`
	Visibility  string             `json:"visibility"`
	Options     []IssueFieldOption `json:"options,omitempty"`

	CreatedAt      *string `json:"created_at,omitempty"`
	FullDatabaseID *string `json:"full_database_id,omitempty"`
}

func issueFieldOf(op string, node issueFieldNodeJSON) (IssueField, error) {
	if node.ID == "" || node.Name == "" || node.DataType == "" {
		return IssueField{}, invalidEntry(op, "an issue field")
	}
	field := IssueField{ID: node.ID, Name: node.Name, DataType: strings.ToLower(node.DataType),
		Visibility: strings.ToLower(node.Visibility), CreatedAt: gqlName(node.CreatedAt),
		FullDatabaseID: node.FullDatabaseID.text()}
	if node.Description != nil {
		field.Description = *node.Description
	}
	for _, option := range node.Options {
		item := IssueFieldOption{ID: option.ID, Name: option.Name, Color: strings.ToLower(option.Color),
			Priority: option.Priority, DatabaseID: option.DatabaseID, FullDatabaseID: option.FullDatabaseID.text()}
		if option.Description != nil {
			item.Description = *option.Description
		}
		field.Options = append(field.Options, item)
	}
	return field, nil
}

// issueFieldsListOptions is the paging of github.issue-fields.list.
type issueFieldsListOptions struct {
	Limit  int    `json:"limit"`
	Cursor string `json:"cursor"`
}

func (o *issueFieldsListOptions) normalize(bound target) ([]byte, string, error) {
	limit, err := normalizeLimit(o.Limit)
	if err != nil {
		return nil, "", err
	}
	o.Limit = limit
	binding := fingerprint("issuefields", bound.String())
	after, err := decodeCursor(binding, o.Cursor)
	return binding, after, err
}

// IssueFieldList is one batch of issue fields.
type IssueFieldList struct {
	IssueFields []IssueField `json:"issue_fields"`
	NextCursor  string       `json:"next_cursor,omitempty"`
	HasMore     bool         `json:"has_more"`
}

// issueFieldsPage reads one server page of the issue fields of the bound target.
func (c *Client) issueFieldsPage(ctx context.Context, op string, first int, after string) (*issueFieldsConnectionJSON,
	error) {
	variables := map[string]any{"owner": c.target.owner, "first": first, "after": nil}
	if after != "" {
		variables["after"] = after
	}
	var repository issueFieldsRepoPageJSON
	var user issueFieldsUserPageJSON
	var organization issueFieldsOrgPageJSON
	query, page := issueFieldsOrgQuery, any(&organization)
	switch {
	case c.target.kind == kindRepository:
		variables["name"] = c.target.repo
		query, page = issueFieldsRepoQuery, &repository
	case c.target.scope == "users":
		query, page = issueFieldsUserQuery, &user
	}
	if err := c.graphql(ctx, op, query, variables, page); err != nil {
		return nil, actionsFailure(err, issueFieldsReadPermission)
	}
	var connection *issueFieldsConnectionJSON
	found := true
	switch {
	case c.target.kind == kindRepository:
		if found = repository.Repository != nil; found {
			connection = repository.Repository.IssueFields
		}
	case c.target.scope == "users":
		if found = user.User != nil; found {
			connection = user.User.IssueFields
		}
	default:
		if found = organization.Organization != nil; found {
			connection = organization.Organization.IssueFields
		}
	}
	if !found {
		return nil, notFound(op, subject{in: c.target})
	}
	if connection == nil {
		return nil, invalidResponse(op, false)
	}
	return connection, nil
}

// hiddenIssueFields reports that an empty organization list is not the truth: GitHub answers a token without
// the organization read right with no fields and no error, while a repository of the organization still shows
// them. A probe that fails or finds nothing claims nothing.
func (c *Client) hiddenIssueFields(ctx context.Context, op string) error {
	var probe struct {
		Organization struct {
			Repositories struct {
				Nodes []struct {
					IssueFields struct {
						TotalCount int `json:"totalCount"`
					} `json:"issueFields"`
				} `json:"nodes"`
			} `json:"repositories"`
		} `json:"organization"`
	}
	if c.graphql(ctx, op, issueFieldsProbeQuery, map[string]any{"owner": c.target.owner}, &probe) != nil {
		return nil
	}
	nodes := probe.Organization.Repositories.Nodes
	if len(nodes) == 0 || nodes[0].IssueFields.TotalCount == 0 {
		return nil
	}
	return &provider.Error{Class: provider.ClassPermission, Op: op, Message: issueFieldsHiddenMessage}
}

const issueFieldsHiddenMessage = "this token may not read the issue fields at organization level: GitHub lists " +
	"none there, but a repository of the organization has some; pass repository instead, or use a token with " +
	"read:org (classic) or the organization permission Issue types: read (fine-grained)"

// listIssueFields reads one server page of the issue fields of the bound target.
func (c *Client) listIssueFields(ctx context.Context, options issueFieldsListOptions, binding []byte,
	after string) (*IssueFieldList, error) {
	const op = "list issue fields"
	connection, err := c.issueFieldsPage(ctx, op, options.Limit, after)
	if err != nil {
		return nil, err
	}
	if after == "" && len(connection.Nodes) == 0 && !connection.PageInfo.HasNextPage &&
		c.target.kind == kindOwner && c.target.scope == "orgs" {
		if err := c.hiddenIssueFields(ctx, op); err != nil {
			return nil, err
		}
	}
	result := &IssueFieldList{IssueFields: make([]IssueField, 0, len(connection.Nodes))}
	for _, node := range connection.Nodes {
		field, err := issueFieldOf(op, node)
		if err != nil {
			return nil, err
		}
		result.IssueFields = append(result.IssueFields, field)
	}
	if connection.PageInfo.HasNextPage {
		if connection.PageInfo.EndCursor == "" {
			return nil, invalidResponse(op, false)
		}
		result.HasMore, result.NextCursor = true, encodeCursor(binding, connection.PageInfo.EndCursor)
	}
	return result, nil
}

// issueFieldsReadPermission names what a token needs to read the issue fields of a repository or an
// organization. GitHub decides on every request; this names the requirement and never claims what the
// configured token holds.
const issueFieldsReadPermission = "GitHub refused this token the issue fields of this repository or owner; " +
	"reading them needs read:org (read:user for a user account) on a classic token, or, as far as GitHub " +
	"documents it, the organization permission Issue types: read, or Administration: read, on a fine-grained token"

func invokeIssueFieldsList(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var options issueFieldsListOptions
	if err := json.Unmarshal(raw, &options); err != nil {
		return nil, unreadable("list issue fields")
	}
	bound, err := selectIssueFieldsTarget(resolved, raw)
	if err != nil {
		return nil, err
	}
	binding, after, err := options.normalize(bound)
	if err != nil {
		return nil, err
	}
	client, err := openAt(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	return bound.issueFieldsLocate(client.listIssueFields(ctx, options, binding, after))
}

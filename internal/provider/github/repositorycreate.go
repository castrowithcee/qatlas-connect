package github

import (
	"context"
	"encoding/json"
	"net/url"
	"reflect"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// The settings github.repositories.create sends in the same request as the repository itself. Names and forms
// follow github.repository-settings.update, and github.custom-properties.set for properties. team is the
// team's slug, resolved inside the owning organization to the team_id GitHub takes.

var hashAlgorithmValues = []string{"sha1", "sha256"}

// repositoryCreateSettings are the settings GitHub takes under these very names on both create routes, except
// HasDiscussions, which only the route of the token's own account takes.
type repositoryCreateSettings struct {
	Homepage                 string `json:"homepage,omitempty"`
	HasIssues                *bool  `json:"has_issues,omitempty"`
	HasProjects              *bool  `json:"has_projects,omitempty"`
	HasWiki                  *bool  `json:"has_wiki,omitempty"`
	HasDownloads             *bool  `json:"has_downloads,omitempty"`
	HasDiscussions           *bool  `json:"has_discussions,omitempty"`
	IsTemplate               *bool  `json:"is_template,omitempty"`
	GitignoreTemplate        string `json:"gitignore_template,omitempty"`
	LicenseTemplate          string `json:"license_template,omitempty"`
	AllowSquashMerge         *bool  `json:"allow_squash_merge,omitempty"`
	AllowMergeCommit         *bool  `json:"allow_merge_commit,omitempty"`
	AllowRebaseMerge         *bool  `json:"allow_rebase_merge,omitempty"`
	AllowAutoMerge           *bool  `json:"allow_auto_merge,omitempty"`
	DeleteBranchOnMerge      *bool  `json:"delete_branch_on_merge,omitempty"`
	SquashMergeCommitTitle   string `json:"squash_merge_commit_title,omitempty"`
	SquashMergeCommitMessage string `json:"squash_merge_commit_message,omitempty"`
	MergeCommitTitle         string `json:"merge_commit_title,omitempty"`
	MergeCommitMessage       string `json:"merge_commit_message,omitempty"`
	HashAlgorithm            string `json:"hash_algorithm,omitempty"`
}

// repositoryCreateOptions are the optional settings arguments of github.repositories.create.
type repositoryCreateOptions struct {
	repositoryCreateSettings
	Team       string                `json:"team"`
	Properties []CustomPropertyValue `json:"properties"`
}

var repositoryNotAppliedField = capability.Field{Name: "not_applied", Description: "Requested settings " +
	"GitHub's answer shows with another value; the repository exists, set them with " +
	"github.repository-settings.update or github.custom-properties.set"}

const repositoryCreatedRequired = `"required":["repository","owner","private"],"additionalProperties":false}`

const templateNameSchema = `{"type":"string","minLength":1,"maxLength":100}`

var repositoryCreateProperties = `"homepage":{"type":"string","maxLength":2048},` +
	`"has_issues":{"type":"boolean"},"has_projects":{"type":"boolean"},"has_wiki":{"type":"boolean"},` +
	`"has_downloads":{"type":"boolean"},"has_discussions":{"type":"boolean"},"is_template":{"type":"boolean"},` +
	`"gitignore_template":` + templateNameSchema + `,"license_template":` + templateNameSchema + `,` +
	`"allow_squash_merge":{"type":"boolean"},"allow_merge_commit":{"type":"boolean"},` +
	`"allow_rebase_merge":{"type":"boolean"},"allow_auto_merge":{"type":"boolean"},` +
	`"delete_branch_on_merge":{"type":"boolean"},` +
	`"squash_merge_commit_title":` + enumSchema(squashTitleValues) + `,` +
	`"squash_merge_commit_message":` + enumSchema(squashMessageValues) + `,` +
	`"merge_commit_title":` + enumSchema(mergeTitleValues) + `,` +
	`"merge_commit_message":` + enumSchema(mergeMessageValues) + `,` +
	`"hash_algorithm":` + enumSchema(hashAlgorithmValues) + `,` +
	`"team":` + slugSchema + `,"properties":` + customPropertyValuesSchema

var repositoryCreateSettingArguments = []capability.Argument{
	{Name: "homepage", Description: "Homepage address, stored as given and never fetched"},
	{Name: "has_issues", Description: "false disables issues"},
	{Name: "has_projects", Description: "false disables projects"},
	{Name: "has_wiki", Description: "false disables the wiki"},
	{Name: "has_downloads", Description: "false disables downloads"},
	{Name: "has_discussions", Description: "true enables discussions; only under the token's own account"},
	{Name: "is_template", Description: "true makes the repository a template repository"},
	{Name: "gitignore_template", Description: "Name of a .gitignore template, for example Go; creates an initial commit"},
	{Name: "license_template", Description: "License keyword, for example mit; creates an initial commit"},
	{Name: "allow_squash_merge", Description: "true to allow squash-merging pull requests"},
	{Name: "allow_merge_commit", Description: "true to allow merging pull requests with a merge commit"},
	{Name: "allow_rebase_merge", Description: "true to allow rebase-merging pull requests"},
	{Name: "allow_auto_merge", Description: "true to allow auto-merge on pull requests"},
	{Name: "delete_branch_on_merge", Description: "true to delete head branches after a merge"},
	{Name: "squash_merge_commit_title", Description: "PR_TITLE or COMMIT_OR_PR_TITLE"},
	{Name: "squash_merge_commit_message", Description: "PR_BODY, COMMIT_MESSAGES, or BLANK; needs squash_merge_commit_title"},
	{Name: "merge_commit_title", Description: "PR_TITLE or MERGE_MESSAGE"},
	{Name: "merge_commit_message", Description: "PR_BODY, PR_TITLE, or BLANK; needs merge_commit_title"},
	{Name: "hash_algorithm", Description: "sha1 (default) or sha256, a preview of GitHub; permanent"},
	{Name: "team", Description: "Slug of a team of the organization that gets access to the repository; " +
		"only under an organization, and needs github.team-repositories.set in the tools list"},
	{Name: "properties", Description: "Custom property values, each property_name and value (a string, an " +
		"array of strings for a multi-select property, or null); only under an organization, and needs " +
		"github.custom-properties.set in the tools list"},
}

// check refuses, before any credential is resolved, a setting the chosen route does not take or a combination
// GitHub's contract rules out. organization reports the organization route, tools is the connection's list.
func (a *repositoryCreateArguments) check(raw json.RawMessage, organization bool, tools []string) error {
	if err := a.checkRoute(organization); err != nil {
		return err
	}
	if err := a.checkGrants(tools); err != nil {
		return err
	}
	switch {
	case !validRepositoryText(a.Homepage):
		return invalidRequest("homepage must be text of at most 2048 bytes without control characters")
	case a.SquashMergeCommitMessage != "" && a.SquashMergeCommitTitle == "":
		return invalidRequest("squash_merge_commit_message needs squash_merge_commit_title")
	case a.MergeCommitMessage != "" && a.MergeCommitTitle == "":
		return invalidRequest("merge_commit_message needs merge_commit_title")
	case isFalse(a.AllowMergeCommit) && isFalse(a.AllowSquashMerge) && isFalse(a.AllowRebaseMerge):
		return invalidRequest("at least one merge method must stay allowed; allow_merge_commit, " +
			"allow_squash_merge, and allow_rebase_merge must not all be false")
	}
	if a.Team != "" {
		if err := checkTeam("team", a.Team); err != nil {
			return err
		}
	}
	return a.checkProperties(raw)
}

// checkRoute refuses an argument the create route of this owner does not take.
func (a *repositoryCreateArguments) checkRoute(organization bool) error {
	switch {
	case organization && a.HasDiscussions != nil:
		return invalidRequest("has_discussions is only taken for a repository under the token's own account; " +
			"enable it afterwards with github.repository-settings.update")
	case !organization && a.Team != "":
		return invalidRequest("team is only taken for a repository under an organization; pass owner")
	case !organization && a.Properties != nil:
		return invalidRequest("properties is only taken for a repository under an organization; pass owner")
	}
	return nil
}

// checkGrants keeps team and properties to connections whose tools list names the tool that makes the same
// change afterwards: a team gains access, and a property can decide which rulesets apply.
func (a *repositoryCreateArguments) checkGrants(tools []string) error {
	if a.Team != "" {
		if err := needListed("team", teamRepositoriesSet, tools); err != nil {
			return err
		}
	}
	if len(a.Properties) > 0 {
		return needListed("properties", customPropertiesSet, tools)
	}
	return nil
}

// needListed refuses an argument with the effect of a tool that only a tools list releases.
func needListed(argument string, tool capability.Descriptor, tools []string) error {
	if config.ToolListCovers(Provider, tools, tool.Tool()) {
		return nil
	}
	return invalidRequest(argument + " needs " + tool.ID + " in the tools list of this connection; omit " +
		argument + ", or have it added")
}

func (a *repositoryCreateArguments) checkProperties(raw json.RawMessage) error {
	if a.Properties == nil {
		return nil
	}
	encoded, err := json.Marshal(a.Properties)
	if err != nil {
		return unreadable(repositoriesCreate.ID)
	}
	if err := checkCustomPropertiesSize(raw, encoded, nil); err != nil {
		return err
	}
	names := make([]string, 0, len(a.Properties))
	for _, property := range a.Properties {
		if slices.Contains(names, property.PropertyName) {
			return invalidRequest("properties names one property_name more than once")
		}
		names = append(names, property.PropertyName)
	}
	return nil
}

// createRepositoryBody is the create request, after the one read a team needs.
func (c *Client) createRepositoryBody(ctx context.Context, a *repositoryCreateArguments) (map[string]any, error) {
	teamID, err := c.repositoryTeamID(ctx, a.Team)
	if err != nil {
		return nil, err
	}
	body, err := a.body(teamID)
	if err != nil {
		return nil, providerError("create repository", "the request could not be built")
	}
	return body, nil
}

// body is the create request. teamID is 0 without a team.
func (a *repositoryCreateArguments) body(teamID int64) (map[string]any, error) {
	encoded, err := json.Marshal(a.repositoryCreateSettings)
	if err != nil {
		return nil, err
	}
	body := map[string]any{}
	if err := json.Unmarshal(encoded, &body); err != nil {
		return nil, err
	}
	body["name"], body["private"] = a.Name, a.Private == nil || *a.Private
	if a.Description != "" {
		body["description"] = a.Description
	}
	if a.AutoInit {
		body["auto_init"] = true
	}
	if teamID != 0 {
		body["team_id"] = teamID
	}
	if len(a.Properties) > 0 {
		values := map[string]json.RawMessage{}
		for _, property := range a.Properties {
			values[property.PropertyName] = property.Value
		}
		body["custom_properties"] = values
	}
	return body, nil
}

// repositoryTeamID reads the id of a team of the organization the client is bound to, so a team of another
// organization is never granted access.
func (c *Client) repositoryTeamID(ctx context.Context, slug string) (int64, error) {
	const op = "get team"
	if slug == "" {
		return 0, nil
	}
	var team struct {
		ID int64 `json:"id"`
	}
	err := c.rest(ctx, op, c.orgPath("teams/"+url.PathEscape(slug)), &team)
	switch {
	case isNotFound(err):
		return 0, invalidRequest("team must name a team of this organization, as github.teams.list reports " +
			"it; nothing was created")
	case err != nil:
		return 0, actionsFailure(err, organizationTeamsReadPermission)
	case team.ID < 1:
		return 0, invalidResponse(op, false)
	}
	return team.ID, nil
}

// repositoryNotApplied names the requested settings GitHub's answer shows with another value. A setting the
// answer does not carry cannot be compared.
func repositoryNotApplied(sent map[string]any, data []byte) []string {
	var answer map[string]any
	encoded, err := json.Marshal(sent)
	var requested map[string]any
	if err != nil || json.Unmarshal(encoded, &requested) != nil || json.Unmarshal(data, &answer) != nil {
		return nil
	}
	var names []string
	for name, want := range requested {
		got, present := answer[name]
		// name, private, description, and auto_init are not settings; private is reported on its own.
		if !present || name == "name" || name == "private" || name == "description" {
			continue
		}
		if name == "custom_properties" {
			if !propertiesApplied(want, got) {
				names = append(names, "properties")
			}
		} else if !reflect.DeepEqual(want, got) {
			names = append(names, name)
		}
	}
	slices.SortFunc(names, strings.Compare)
	return names
}

// propertiesApplied compares only the properties sent; GitHub answers with the organization's defaults too.
func propertiesApplied(want, got any) bool {
	values, _ := want.(map[string]any)
	held, ok := got.(map[string]any)
	if !ok {
		return false
	}
	for name, value := range values {
		if !reflect.DeepEqual(value, held[name]) {
			return false
		}
	}
	return true
}

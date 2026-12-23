package github

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// A project can be linked to a repository and to a team while it is created (CreateProjectV2Input). Both are
// named like github.projects.link and github.projects.link-team name them and are resolved to nodes first.

const createdProjectOutput = `{"type":"object","properties":{"created":{"type":"object","properties":{` +
	`"project":{"type":"string"},` + projectStateProperties + `},"required":["project",` + projectStateRequired +
	`],"additionalProperties":false},"not_applied":{"type":"array","items":{"type":"object","properties":{` +
	`"argument":{"type":"string","enum":["repository","team"]},` +
	`"result":{"type":"string","enum":["not_set"]},"tool":{"type":"string"}},` +
	`"required":["argument","result","tool"],"additionalProperties":false}}},"required":["created"],` +
	`"additionalProperties":false}`

// CreatedProject is the answer of a project create.
type CreatedProject struct {
	Created
	NotApplied []NotAppliedLink `json:"not_applied,omitempty"`
}

// NotAppliedLink is one requested link GitHub's answer does not show.
type NotAppliedLink struct {
	Argument string `json:"argument"`
	Result   string `json:"result"`
	Tool     string `json:"tool"`
}

var projectsCreate = capability.Descriptor{
	ID:      Provider + ".projects.create",
	Version: 1,
	Title:   "Create a GitHub project",
	Description: "Create one empty project of a user or an organization a connection names as an " +
		"owner target, optionally linked to a repository and a team; a repeated call creates a second project",
	Tags:     []string{"github", "projects", "create", "planning"},
	Risk:     changeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"title":` + titleSchema + `,"repository":` + repoSchema + `,` +
		`"team":` + slugSchema + `},` +
		`"required":["title"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(createdProjectOutput),
	Arguments: []capability.Argument{
		{Name: "title", Description: "Project title, 1 to 256 characters", Required: true},
		{Name: "repository", Description: "Repository to link the project to, as OWNER/REPO; must lie inside the " +
			"connection's targets"},
		{Name: "team", Description: "Slug of a team of the owning organization to link the project to, which " +
			"grants it read access; refused for a user, and needs github.projects.link-team in the tools list"},
	},
	Fields: []capability.Field{createdField, {Name: "not_applied", Description: "Each requested link GitHub did " +
		"not set, with the tool that sets it afterwards; the project exists either way"}},
	Examples: []capability.Example{{
		Description: "Create a project of an organization",
		Arguments:   json.RawMessage(`{"owner":"orgs/octo-org","title":"Roadmap 2027"}`),
	}},
}

// createProject creates one empty project of the bound owner, linked to repo and team when they are named.
func (c *Client) createProject(ctx context.Context, title string, repo target, team string) (*CreatedProject, error) {
	const op = "create project"
	if c.target.kind != kindOwner {
		return nil, providerError(op, "this client is not bound to an owner")
	}
	links, ownerID, err := c.createLinks(ctx, op, repo, team)
	if err != nil {
		return nil, err
	}
	document, variables := createProjectDocument(ownerID, title, links)
	var answer struct {
		Create *struct {
			Project *struct {
				projectStateJSON
				Repositories linkedNodesJSON `json:"repositories"`
				Teams        linkedNodesJSON `json:"teams"`
			} `json:"projectV2"`
		} `json:"create"`
	}
	if err := c.mutate(ctx, op, document, variables, &answer); err != nil {
		return nil, err
	}
	if answer.Create == nil || answer.Create.Project == nil {
		return nil, invalidResponse(op, true)
	}
	project := answer.Create.Project
	state, err := stateOf(op, c.target, &projectAnswerJSON{Project: &project.projectStateJSON})
	if err != nil {
		return nil, err
	}
	result := &CreatedProject{Created: Created{Created: *state}}
	for _, link := range links {
		nodes, tool := project.Repositories, projectsLink.ID
		if link.argument == "team" {
			nodes, tool = project.Teams, teamsLink.ID
		}
		if !nodes.holds(link.id) {
			result.NotApplied = append(result.NotApplied,
				NotAppliedLink{Argument: link.argument, Result: "not_set", Tool: tool})
		}
	}
	return result, nil
}

// createLink is one resolved link of a new project: its argument, input member, answer selection, and node.
type createLink struct {
	argument, input, connection, id string
}

type linkedNodesJSON struct {
	Nodes []struct {
		ID string `json:"id"`
	} `json:"nodes"`
}

func (linked linkedNodesJSON) holds(id string) bool {
	for _, node := range linked.Nodes {
		if node.ID == id {
			return true
		}
	}
	return false
}

// createProjectDocument is createProjectMutation, extended by the named links.
func createProjectDocument(ownerID, title string, links []createLink) (string, map[string]any) {
	variables := map[string]any{"owner": ownerID, "title": title}
	if len(links) == 0 {
		return createProjectMutation, variables
	}
	declarations, inputs, selection := "$owner:ID!,$title:String!", "ownerId:$owner,title:$title",
		"number title url closed public"
	for _, link := range links {
		declarations += ",$" + link.argument + ":ID!"
		inputs += "," + link.input + ":$" + link.argument
		selection += " " + link.connection + "(first:10){nodes{id}}"
		variables[link.argument] = link.id
	}
	return "mutation(" + declarations + "){create:createProjectV2(input:{" + inputs + "}){projectV2{" + selection +
		"}}}", variables
}

// createLinks resolves the owner of a new project and the nodes it is linked to. Without a team the owner is
// read as before; a team is read inside the owning organization, so it can be no team of another one.
func (c *Client) createLinks(ctx context.Context, op string, repo target, team string) ([]createLink, string, error) {
	var links []createLink
	var ownerID string
	var err error
	if team == "" {
		ownerID, err = c.ownerID(ctx, op, c.target)
	} else {
		var teamID string
		ownerID, teamID, err = c.ownerTeam(ctx, op, team)
		links = append(links, createLink{"team", "teamId", "teams", teamID})
	}
	if err != nil || repo.kind != kindRepository {
		return links, ownerID, err
	}
	var answer struct {
		Repository *struct {
			ID string `json:"id"`
		} `json:"repository"`
	}
	if err := c.graphql(ctx, op, `query($repoOwner:String!,$repoName:String!){repository(owner:$repoOwner,`+
		`name:$repoName){id}}`, map[string]any{"repoOwner": repo.owner, "repoName": repo.repo}, &answer); err != nil {
		return nil, "", err
	}
	if answer.Repository == nil || answer.Repository.ID == "" {
		return nil, "", notFound(op, subject{in: repo})
	}
	return append(links, createLink{"repository", "repositoryId", "repositories", answer.Repository.ID}), ownerID, nil
}

// ownerTeam resolves the owning organization and one of its teams in one query.
func (c *Client) ownerTeam(ctx context.Context, op, slug string) (string, string, error) {
	var answer struct {
		Owner *struct {
			ID   string `json:"id"`
			Team *struct {
				ID string `json:"id"`
			} `json:"team"`
		} `json:"owner"`
	}
	err := c.graphql(ctx, op, `query($owner:String!,$team:String!){owner:organization(login:$owner){id `+
		`team(slug:$team){id}}}`, map[string]any{"owner": c.target.owner, "team": slug}, &answer)
	var providerErr *provider.Error
	if errors.As(err, &providerErr) && providerErr.Class == provider.ClassPermission {
		providerErr.Message += "; reading teams needs read:org on a classic token, or Members: read of " +
			"the organization on a fine-grained one"
	}
	switch {
	case err != nil:
		return "", "", err
	case answer.Owner == nil || answer.Owner.ID == "":
		return "", "", notFound(op, subject{in: c.target})
	case answer.Owner.Team == nil || answer.Owner.Team.ID == "":
		return "", "", notFound(op, subject{what: "team " + slug + " of " + c.target.scope + "/" + c.target.owner})
	}
	return answer.Owner.ID, answer.Owner.Team.ID, nil
}

func invokeProjectsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var arguments struct {
		Title      string `json:"title"`
		Repository string `json:"repository"`
		Team       string `json:"team"`
	}
	if err := json.Unmarshal(raw, &arguments); err != nil {
		return nil, unreadable("create project")
	}
	owner, err := selectOwner(resolved, kindOwner, raw)
	if err != nil {
		return nil, err
	}
	if err := refuseNewProject(resolved, owner); err != nil {
		return nil, err
	}
	if err := checkProjectTitle(arguments.Title); err != nil {
		return nil, err
	}
	// The repository is a target of its own; it never defaults to the only one of the connection.
	var repo target
	if arguments.Repository != "" {
		if repo, err = selectTarget(resolved, kindRepository, raw); err != nil {
			return nil, err
		}
	}
	if arguments.Team != "" {
		if err := checkTeam("team", arguments.Team); err != nil {
			return nil, err
		}
		if err := checkTeamOwner(owner); err != nil {
			return nil, err
		}
		// A team link grants access, which only a tools list that names link-team releases.
		if !config.ToolListCovers(Provider, resolved.Tools, teamsLink.Tool()) {
			return nil, invalidRequest("team needs " + teamsLink.ID + " in the tools list of this connection; " +
				"omit team, or have it added")
		}
	}
	client, err := openAt(ctx, resolved, secrets, red, owner)
	if err != nil {
		return nil, err
	}
	return owner.locate(client.createProject(ctx, arguments.Title, repo, arguments.Team))
}

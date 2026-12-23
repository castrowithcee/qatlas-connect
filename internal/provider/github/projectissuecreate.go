package github

import (
	"encoding/json"
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// github.project-issues.create sets type, milestone, issue fields, and parent the way github.issues.create
// does: in the one create request, with the same resolution and proof. The issue status of that request is
// not offered, since GitHub has it in public preview.

var projectIssueInput = json.RawMessage(`{"type":"object","properties":{"repository":` + repoSchema + `,` +
	issueContentKeys + `,"fields":` + fieldsSchema + `,"milestone":` + milestoneCreateSchema + `,` +
	`"type":` + typeCreateSchema + `,"issue_fields":` + issueFieldValuesSchema + `,` +
	`"parent_number":` + numberSchema + `,"parent_repository":` + repoSchema + `},` +
	`"required":["title"],"additionalProperties":false}`)

var projectIssueExample = capability.Example{
	Description: "Open a planned sub-issue with type, milestone, and an issue field",
	Arguments: json.RawMessage(`{"repository":"octo-org/example","title":"Crash on start","type":"Bug",` +
		`"milestone":3,"issue_fields":[{"field_id":"IF_kwDOAxxxx","single_select_option_id":"IFO_kwDOAyyyy"}],` +
		`"parent_number":40,"fields":{"Status":"Todo"}}`),
}

type plannedIssueArguments struct {
	Fields FieldValues `json:"fields"`
	issueCreateArguments
}

func projectIssueOutput() json.RawMessage {
	var schema map[string]json.RawMessage
	var properties map[string]json.RawMessage
	if json.Unmarshal([]byte(planningOutput), &schema) != nil ||
		json.Unmarshal(schema["properties"], &properties) != nil {
		panic("the planning output schema is not valid JSON")
	}
	addProofSchema(properties)
	schema["properties"], _ = json.Marshal(properties)
	encoded, _ := json.Marshal(schema)
	return encoded
}

func projectIssueArguments() []capability.Argument {
	// The arguments github.issues.create adds to the plain issue: milestone to parent_repository.
	extras := slices.Clone(issuesCreate.Arguments[4:])
	for i := range extras {
		if extras[i].Name == "issue_fields" {
			extras[i].Description = "Values of the organization's issue fields, not project fields (those are " +
				"fields), each as an entry of the fields argument of github.issue-fields.set; delete does not " +
				"apply; at most 20"
		}
	}
	return slices.Concat([]capability.Argument{
		{Name: "title", Description: "Issue title, 1 to 256 characters", Required: true},
		issueContentArguments[1],
		{Name: "labels", Description: "Label names to set"},
		{Name: "assignees", Description: "Assignee logins to set"},
		{Name: "fields", Description: fieldsDescription},
		repositoryArgument,
	}, extras)
}

func projectIssueFields() []capability.Field {
	return slices.Concat([]capability.Field{
		{Name: "issue", Description: "Number, repository, and URL of the created issue"},
	}, planningFields, issuesCreate.Fields[len(issuesCreate.Fields)-2:])
}

// on is the client bound to one repository, for the issue requests of a project tool.
func (c *Client) on(repository target) *Client {
	bound := *c
	bound.target = repository
	return &bound
}

// PlannedIssue is the answer of a created planned issue: the project change plus what GitHub set of the
// requested issue values.
type PlannedIssue struct {
	Planning
	IssueProof
}

// settle makes an answer with an unproven value incomplete: a requested step did not succeed.
func (p *PlannedIssue) settle() *PlannedIssue {
	if len(p.NotApplied) == 0 {
		return p
	}
	p.Complete = false
	if p.Error == "" {
		p.Error = "the issue was created, but not every requested value is set; see not_applied and do not " +
			"create it again"
	}
	return p
}

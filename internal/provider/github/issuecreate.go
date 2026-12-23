package github

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// github.issues.create opens an issue with exactly one REST request. Type, milestone, issue field values, and
// the parent issue travel in that request ("Create an issue", https://docs.github.com/en/rest/issues/issues),
// which takes the numeric field id and, for a select field, the option name, and the numeric id of the
// parent issue; the arguments name fields and options by the node identifiers github.issue-fields.list
// reports, so they are resolved to the REST form before the request. GitHub silently drops a type, a
// milestone, and field values it does not accept, so every requested value is proven from GitHub's answer or
// a read afterwards, and the answer names every one it could not prove.

const (
	milestoneCreateSchema = numberSchema
	typeCreateSchema      = `{"type":"string","minLength":1,"maxLength":100}`
)

var issuesCreate = capability.Descriptor{
	ID:            Provider + ".issues.create",
	Version:       2,
	DefaultFields: append(slices.Clone(issueChangeFields), "applied", "not_applied"),
	Title:         "Create a GitHub issue",
	Description: "Open one issue in a repository a connection allows, optionally with issue type, milestone, " +
		"issue fields, and parent issue; a repeated call opens a second issue, and GitHub creates any label " +
		"the repository does not have yet",
	Tags:     []string{"github", "issues", "create"},
	Risk:     changeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + issueContentKeys + `,` +
		`"milestone":` + milestoneCreateSchema + `,"type":` + typeCreateSchema + `,` +
		`"issue_fields":` + issueFieldValuesSchema + `,"parent_number":` + numberSchema + `,` +
		`"parent_repository":` + repoSchema + `},"required":["title"],"additionalProperties":false}`),
	OutputSchema: createdIssueSchema(),
	Arguments: []capability.Argument{
		{Name: "title", Description: "Issue title, 1 to 256 characters", Required: true},
		issueContentArguments[1],
		{Name: "labels", Description: "Label names to set"},
		{Name: "assignees", Description: "Assignee logins to set"},
		{Name: "milestone", Description: "Milestone number to set, as github.milestones.list reports it"},
		{Name: "type", Description: "Issue type name to set, as github.issue-types.list reports it"},
		{Name: "issue_fields", Description: "Issue field values to set, each as an entry of the fields " +
			"argument of github.issue-fields.set; delete does not apply; at most 20"},
		{Name: "parent_number", Description: "Number of the parent issue the new issue becomes a sub-issue of"},
		{Name: "parent_repository", Description: "Repository of the parent issue as OWNER/REPO, when it " +
			"differs from the new issue's; must lie inside the connection's targets"},
	},
	Fields: append(slices.Clone(issuesGet.Fields),
		capability.Field{Name: "applied", Description: "Type, milestone, parent, and issue fields GitHub " +
			"set, proven by its answer or a read afterwards; absent when none was requested"},
		capability.Field{Name: "not_applied", Description: "Each requested value GitHub did not set " +
			"(not_set) or the call could not prove (not_verifiable), with the tool that sets it afterwards; " +
			"the issue exists either way"}),
	Examples: []capability.Example{{
		Description: "Open an issue with a label",
		Arguments:   json.RawMessage(`{"title":"Crash on start","body":"Steps to reproduce","labels":["bug"]}`),
	}, {
		Description: "Open an issue with type, milestone, an issue field, and a parent issue",
		Arguments: json.RawMessage(`{"title":"Crash on start","type":"Bug","milestone":3,` +
			`"issue_fields":[{"field_id":"IF_kwDOAxxxx","single_select_option_id":"IFO_kwDOAyyyy"}],` +
			`"parent_number":40}`),
	}},
}

// createdIssueSchema is the output schema of an issue plus the proof of its requested values.
func createdIssueSchema() json.RawMessage {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
		Additional bool                       `json:"additionalProperties"`
		Type       string                     `json:"type"`
	}
	if json.Unmarshal(issuesGet.OutputSchema, &schema) != nil {
		panic("the issue output schema is not valid JSON")
	}
	addProofSchema(schema.Properties)
	encoded, _ := json.Marshal(schema)
	return encoded
}

// addProofSchema adds the output members of IssueProof.
func addProofSchema(properties map[string]json.RawMessage) {
	properties["applied"] = json.RawMessage(`{"type":"object","properties":{"type":{"type":"string"},` +
		`"milestone":{"type":"integer"},"parent":` + issueRefOutput + `,` +
		`"issue_fields":{"type":"array","items":{"type":"string"}}},"additionalProperties":false}`)
	properties["not_applied"] = json.RawMessage(`{"type":"array","items":{"type":"object","properties":{` +
		`"argument":{"type":"string","enum":["type","milestone","parent","issue_fields"]},` +
		`"field_id":{"type":"string"},"result":{"type":"string","enum":["not_set","not_verifiable"]},` +
		`"tool":{"type":"string"}},"required":["argument","result","tool"],"additionalProperties":false}}`)
}

// issueCreateArguments is github.issues.create's input: the issue content plus what GitHub sets with it.
type issueCreateArguments struct {
	IssueContent
	IssueFields      []issueFieldValueArgument `json:"issue_fields"`
	ParentNumber     int                       `json:"parent_number"`
	ParentRepository string                    `json:"parent_repository"`
}

// extras reports whether the call asks for anything beyond the plain issue.
func (a issueCreateArguments) extras() bool {
	return a.Milestone != nil || a.Type != nil || a.IssueFields != nil || a.ParentNumber != 0
}

// check applies every bound before a credential is resolved, with the checks github.issue-fields.set applies
// to each field value.
func (a issueCreateArguments) check() error {
	if err := a.IssueContent.check(true); err != nil {
		return err
	}
	if a.Milestone != nil && *a.Milestone < 1 {
		return invalidRequest("milestone must be a positive milestone number")
	}
	if a.Type != nil && *a.Type == "" {
		return invalidRequest("type must name an issue type")
	}
	if a.IssueFields != nil {
		if err := checkCreateFields(a.IssueFields); err != nil {
			return err
		}
	}
	switch {
	case a.ParentNumber == 0 && a.ParentRepository != "":
		return invalidRequest("parent_repository needs parent_number")
	case a.ParentNumber != 0:
		return checkNumber(a.ParentNumber)
	}
	return nil
}

func checkCreateFields(values []issueFieldValueArgument) error {
	if len(values) == 0 || len(values) > 20 {
		return invalidRequest("issue_fields must name 1 to 20 field values")
	}
	seen := map[string]bool{}
	for _, value := range values {
		if err := value.check(); err != nil {
			return err
		}
		if value.Delete != nil && *value.Delete {
			return invalidRequest("issue_fields cannot delete a value on a new issue")
		}
		if seen[value.FieldID] {
			return invalidRequest("issue_fields names a field more than once")
		}
		seen[value.FieldID] = true
	}
	return nil
}

func invokeIssuesCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var arguments issueCreateArguments
	if err := json.Unmarshal(raw, &arguments); err != nil {
		return nil, unreadable("create issue")
	}
	bound, err := selectTarget(resolved, kindRepository, raw)
	if err != nil {
		return nil, err
	}
	// The parent's repository is held to the connection's targets and exclusions as well, before any
	// credential is resolved.
	parentRepo, err := selectSecondaryRepository(resolved, bound, arguments.ParentRepository)
	if err != nil {
		return nil, err
	}
	if err := arguments.check(); err != nil {
		return nil, err
	}
	client, err := openAt(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	created, _, err := client.createIssueWith(ctx, arguments, parentRepo)
	return bound.locate(created, err)
}

// CreatedIssue is a new issue and, when type, milestone, parent, or issue fields were requested, what GitHub
// set of them and what it did not.
type CreatedIssue struct {
	Issue
	IssueProof
}

// IssueProof says what GitHub set of the values a create requested; empty when none was requested.
type IssueProof struct {
	Applied    *AppliedIssueValues `json:"applied,omitempty"`
	NotApplied []NotAppliedValue   `json:"not_applied,omitempty"`
}

// AppliedIssueValues are the requested values the answer or a later read proved.
type AppliedIssueValues struct {
	Type        string       `json:"type,omitempty"`
	Milestone   int          `json:"milestone,omitempty"`
	Parent      *SubIssueRef `json:"parent,omitempty"`
	IssueFields []string     `json:"issue_fields,omitempty"`
}

// NotAppliedValue is one requested value that is not proven: not_set when GitHub's answer shows it missing,
// not_verifiable when no read could tell. Tool is the tool that sets it on the existing issue.
type NotAppliedValue struct {
	Argument string `json:"argument"`
	FieldID  string `json:"field_id,omitempty"`
	Result   string `json:"result"`
	Tool     string `json:"tool"`
}

// createIssueWith opens the issue once and also returns its node identifier. Everything that can refuse the
// call, the parent and the field identifiers, is resolved before the request; once the issue exists, nothing
// fails the call.
func (c *Client) createIssueWith(ctx context.Context, a issueCreateArguments,
	parentRepo target) (*CreatedIssue, string, error) {
	const op = "create issue"
	if c.target.kind != kindRepository {
		return nil, "", providerError(op, "this connection is not bound to a repository")
	}
	if !a.extras() {
		issue, nodeID, err := c.createIssue(ctx, c.target, a.IssueContent)
		if err != nil {
			return nil, "", err
		}
		return &CreatedIssue{Issue: *issue}, nodeID, nil
	}
	request := requestedValues{content: a.IssueContent, parentNumber: a.ParentNumber, parentRepo: parentRepo}
	extra := map[string]any{}
	if a.ParentNumber != 0 {
		id, err := c.issueDatabaseID(ctx, op, parentRepo, a.ParentNumber)
		if err != nil {
			return nil, "", actionsFailure(err, subIssuesReadPermission)
		}
		extra["parent_issue_id"] = id
	}
	if a.IssueFields != nil {
		fields, err := c.restIssueFields(ctx, a.IssueFields)
		if err != nil {
			return nil, "", err
		}
		request.fields = fields
		extra["issue_field_values"] = restFieldValues(fields)
	}
	issue, raw, err := c.postIssue(ctx, c.target, a.IssueContent, extra)
	if err != nil {
		return nil, "", err
	}
	created := &CreatedIssue{Issue: *issue}
	created.Applied, created.NotApplied = c.proveCreated(ctx, request, raw)
	return created, raw.NodeID, nil
}

// postIssue sends the one request that opens an issue; extra joins the content in the body.
func (c *Client) postIssue(ctx context.Context, repository target, content IssueContent,
	extra map[string]any) (*Issue, restIssueJSON, error) {
	const op = "create issue"
	var raw restIssueJSON
	if err := content.check(true); err != nil {
		return nil, raw, err
	}
	payload := content.payload()
	maps.Copy(payload, extra)
	if err := c.restChange(ctx, op, http.MethodPost, issuesPath(repository), payload, &raw); err != nil {
		return nil, raw, err
	}
	issue, err := issueOf(op, raw, 0, true)
	if err != nil {
		return nil, raw, err
	}
	if raw.NodeID == "" {
		return nil, raw, invalidResponse(op, true)
	}
	return issue, raw, nil
}

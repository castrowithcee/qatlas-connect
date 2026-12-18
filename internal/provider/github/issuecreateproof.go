package github

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Issue fields of a new issue go through the REST form, which names a field by its numeric id and a select
// value by option name; the arguments carry the node identifiers github.issue-fields.list reports. The proof
// reads the values back from GitHub's answer, which lists them as issue_field_values entries.

// restIssueField is one requested field value in the REST form, with what the answer must show for it.
type restIssueField struct {
	nodeID   string
	numeric  int64
	dataType string
	value    any
}

// requestedValues is what a call asked GitHub to set beyond the plain issue.
type requestedValues struct {
	content      IssueContent
	fields       []restIssueField
	parentNumber int
	parentRepo   target
}

func restFieldValues(fields []restIssueField) []map[string]any {
	values := make([]map[string]any, len(fields))
	for i, field := range fields {
		values[i] = map[string]any{"field_id": field.numeric, "value": field.value}
	}
	return values
}

const maxIssueFieldPages = 10

// restIssueFields resolves the requested field values against the issue fields of the repository, before
// the issue exists, so an unknown field, a value of the wrong kind, or an unknown option refuses the call.
func (c *Client) restIssueFields(ctx context.Context, values []issueFieldValueArgument) ([]restIssueField, error) {
	known, err := c.allIssueFields(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[string]IssueField{}
	for _, field := range known {
		byID[field.ID] = field
	}
	resolved := make([]restIssueField, 0, len(values))
	for _, value := range values {
		field, ok := byID[value.FieldID]
		if !ok {
			return nil, invalidRequest("issue_fields names a field the repository does not have; read " +
				"github.issue-fields.list")
		}
		item, err := restIssueFieldOf(field, value)
		if err != nil {
			return nil, err
		}
		resolved = append(resolved, item)
	}
	return resolved, nil
}

func (c *Client) allIssueFields(ctx context.Context) ([]IssueField, error) {
	var all []IssueField
	options := issueFieldsListOptions{Limit: maxLimit}
	binding := fingerprint("issuefields", c.target.String())
	after := ""
	for page := 0; page < maxIssueFieldPages; page++ {
		list, err := c.listIssueFields(ctx, options, binding, after)
		if err != nil {
			return nil, err
		}
		all = append(all, list.IssueFields...)
		if !list.HasMore {
			return all, nil
		}
		if after, err = decodeCursor(binding, list.NextCursor); err != nil {
			return nil, err
		}
	}
	return nil, invalidRequest("the repository holds more issue fields than one call resolves")
}

func restIssueFieldOf(field IssueField, value issueFieldValueArgument) (restIssueField, error) {
	if field.FullDatabaseID == nil {
		return restIssueField{}, invalidResponse("create issue", false)
	}
	numeric, err := strconv.ParseInt(*field.FullDatabaseID, 10, 64)
	if err != nil {
		return restIssueField{}, invalidResponse("create issue", false)
	}
	item := restIssueField{nodeID: field.ID, numeric: numeric, dataType: field.DataType}
	wrong := invalidRequest("issue_fields holds a value that does not fit the type of its field; " +
		"read github.issue-fields.list")
	switch {
	case value.TextValue != nil && field.DataType == "text":
		item.value = *value.TextValue
	case value.NumberValue != nil && field.DataType == "number":
		item.value = *value.NumberValue
	case value.DateValue != nil && field.DataType == "date":
		item.value = *value.DateValue
	case value.SingleSelectOptionID != nil && field.DataType == "single_select":
		names, err := optionNamesOf(field, []string{*value.SingleSelectOptionID})
		if err != nil {
			return restIssueField{}, err
		}
		item.value = names[0]
	case value.MultiSelectOptionIDs != nil && field.DataType == "multi_select":
		names, err := optionNamesOf(field, value.MultiSelectOptionIDs)
		if err != nil {
			return restIssueField{}, err
		}
		item.value = names
	default:
		return restIssueField{}, wrong
	}
	return item, nil
}

func unknownOption() error {
	return invalidRequest("issue_fields names an option its field does not have; read github.issue-fields.list")
}

func optionNamesOf(field IssueField, ids []string) ([]string, error) {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		i := slices.IndexFunc(field.Options, func(option IssueFieldOption) bool { return option.ID == id })
		if i < 0 {
			return nil, unknownOption()
		}
		names = append(names, field.Options[i].Name)
	}
	return names, nil
}

// proveCreated sorts every requested value into applied and not applied. A value GitHub's answer does not
// show is read once more; a failed read leaves it not_verifiable, never applied.
func (c *Client) proveCreated(ctx context.Context, request requestedValues, raw restIssueJSON) (*AppliedIssueValues,
	[]NotAppliedValue) {
	missing := request.unproven(raw)
	if len(missing) > 0 {
		var again restIssueJSON
		if err := c.rest(ctx, "verify created issue", issuePath(c.target, raw.Number), &again); err != nil {
			return request.applied(c.target, missing), notProven(missing, "not_verifiable")
		}
		missing = request.unproven(again)
	}
	return request.applied(c.target, missing), notProven(missing, "not_set")
}

// unproven lists the requested values the issue does not show.
func (r requestedValues) unproven(raw restIssueJSON) []NotAppliedValue {
	var missing []NotAppliedValue
	if r.content.Type != nil && (raw.Type == nil || !strings.EqualFold(raw.Type.Name, *r.content.Type)) {
		missing = append(missing, NotAppliedValue{Argument: "type"})
	}
	if r.content.Milestone != nil && (raw.Milestone == nil || raw.Milestone.Number != *r.content.Milestone) {
		missing = append(missing, NotAppliedValue{Argument: "milestone"})
	}
	if r.parentNumber != 0 && !strings.HasSuffix(strings.ToLower(raw.ParentIssueURL),
		strings.ToLower(fmt.Sprintf("/repos/%s/%s/issues/%d", r.parentRepo.owner, r.parentRepo.repo, r.parentNumber))) {
		missing = append(missing, NotAppliedValue{Argument: "parent"})
	}
	shown := shownFieldValues(raw.IssueFieldValues)
	for _, field := range r.fields {
		if !field.shown(shown[field.numeric]) {
			missing = append(missing, NotAppliedValue{Argument: "issue_fields", FieldID: field.nodeID})
		}
	}
	return missing
}

// shownFieldValue is one issue_field_values entry of an issue answer.
type shownFieldValue struct {
	FieldID     int64                   `json:"issue_field_id"`
	Value       json.RawMessage         `json:"value"`
	SingleName  *struct{ Name string }  `json:"single_select_option"`
	MultiOption []struct{ Name string } `json:"multi_select_options"`
}

// shownFieldValues reads the entries by numeric field id; an answer of another shape shows nothing.
func shownFieldValues(raw json.RawMessage) map[int64]shownFieldValue {
	var entries []shownFieldValue
	shown := map[int64]shownFieldValue{}
	if json.Unmarshal(raw, &entries) != nil {
		return shown
	}
	for _, entry := range entries {
		shown[entry.FieldID] = entry
	}
	return shown
}

// shown reports whether the entry holds the requested value; a value is compared, not only found.
func (f restIssueField) shown(entry shownFieldValue) bool {
	if entry.FieldID == 0 {
		// GitHub lists no entry for an empty field, which is what an empty selection asks for.
		names, ok := f.value.([]string)
		return ok && len(names) == 0
	}
	switch want := f.value.(type) {
	case string:
		var got string
		if entry.SingleName != nil {
			got = entry.SingleName.Name
		} else if json.Unmarshal(entry.Value, &got) != nil {
			return false
		}
		if f.dataType == "date" {
			return strings.HasPrefix(got, want)
		}
		return got == want
	case float64:
		var got float64
		return json.Unmarshal(entry.Value, &got) == nil && got == want
	case []string:
		return sameNames(want, entry)
	}
	return false
}

func sameNames(want []string, entry shownFieldValue) bool {
	var got []string
	for _, option := range entry.MultiOption {
		got = append(got, option.Name)
	}
	if got == nil {
		_ = json.Unmarshal(entry.Value, &got)
	}
	if len(got) != len(want) {
		return false
	}
	remaining := map[string]int{}
	for _, name := range want {
		remaining[name]++
	}
	for _, name := range got {
		if remaining[name]--; remaining[name] < 0 {
			return false
		}
	}
	return true
}

// applied is every requested value that is not in missing.
func (r requestedValues) applied(own target, missing []NotAppliedValue) *AppliedIssueValues {
	lacking := map[string]bool{}
	for _, value := range missing {
		lacking[value.Argument+"/"+value.FieldID] = true
	}
	applied := &AppliedIssueValues{}
	if r.content.Type != nil && !lacking["type/"] {
		applied.Type = *r.content.Type
	}
	if r.content.Milestone != nil && !lacking["milestone/"] {
		applied.Milestone = *r.content.Milestone
	}
	if r.parentNumber != 0 && !lacking["parent/"] {
		ref := subIssueRef(r.parentNumber, r.parentRepo, own)
		applied.Parent = &ref
	}
	for _, field := range r.fields {
		if !lacking["issue_fields/"+field.nodeID] {
			applied.IssueFields = append(applied.IssueFields, field.nodeID)
		}
	}
	return applied
}

// notProven completes the unproven values with their result and the tool that sets them afterwards.
func notProven(missing []NotAppliedValue, result string) []NotAppliedValue {
	tools := map[string]string{"type": "github.issues.update", "milestone": "github.issues.update",
		"parent": "github.sub-issues.add", "issue_fields": "github.issue-fields.set"}
	for i := range missing {
		missing[i].Result, missing[i].Tool = result, tools[missing[i].Argument]
	}
	return missing
}

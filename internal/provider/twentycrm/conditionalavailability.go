package twentycrm

import (
	"bytes"
	"encoding/json"
	"regexp"
)

const (
	// conditionalRuleMaxNodes is the limit of Twenty on the parts of one rule.
	conditionalRuleMaxNodes = 10000
	conditionalRuleMaxBytes = 100000

	conditionalRuleSchema = `{"type":"object"}`

	conditionalRuleForm = "a ConditionalEvaluationNode of Twenty: a tree of objects with type LITERAL, VARIABLE, " +
		"FIELD, COMPARISON, GROUP, NOT, or FUNCTION_CALL"

	errConditionalRule = "conditional_availability must be " + conditionalRuleForm + ", at most 10000 parts"
)

var (
	conditionalPathRegexp       = regexp.MustCompile(`^[A-Za-z_$][\w$]*(\.[A-Za-z_$][\w$]*)*$`)
	conditionalIdentifierRegexp = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)

	conditionalOperators = []string{"EQUAL", "NOT_EQUAL", "LESS_THAN", "LESS_THAN_OR_EQUAL", "GREATER_THAN",
		"GREATER_THAN_OR_EQUAL"}
)

// conditionalFieldNode holds the members of a FIELD node.
type conditionalFieldNode struct {
	Record          *string `json:"record"`
	Field           *string `json:"fieldUniversalIdentifier"`
	Relation        *string `json:"relationFieldUniversalIdentifier"`
	SubField        *string `json:"subFieldName"`
	IsPreviousValue *bool   `json:"isPreviousValue"`
}

// conditionalMembers are the members each node type may carry besides type.
var conditionalMembers = map[string][]string{
	"LITERAL":  {"value"},
	"VARIABLE": {"path"},
	"FIELD": {"record", "fieldUniversalIdentifier", "relationFieldUniversalIdentifier", "subFieldName",
		"isPreviousValue"},
	"COMPARISON":    {"operator", "left", "right"},
	"GROUP":         {"logicalOperator", "children"},
	"NOT":           {"child"},
	"FUNCTION_CALL": {"functionName", "arguments"},
}

// validConditionalRule checks the shape of a visibility rule. Which variables and functions exist depends on
// the place of the rule and stays with Twenty.
func validConditionalRule(raw json.RawMessage) bool {
	count := 0
	return len(raw) <= conditionalRuleMaxBytes && validConditionalNode(raw, &count)
}

func validConditionalNode(raw json.RawMessage, count *int) bool {
	*count++
	var members map[string]json.RawMessage
	if *count > conditionalRuleMaxNodes || json.Unmarshal(raw, &members) != nil || members == nil {
		return false
	}
	var kind string
	if json.Unmarshal(members["type"], &kind) != nil {
		return false
	}
	allowed, known := conditionalMembers[kind]
	for name, value := range members {
		if name != "type" && (!contains(allowed, name) || bytes.Equal(value, []byte("null"))) {
			return false
		}
	}
	return known && validConditionalContent(kind, members, count)
}

func validConditionalContent(kind string, members map[string]json.RawMessage, count *int) bool {
	switch kind {
	case "LITERAL":
		return isScalar(members["value"])
	case "VARIABLE":
		return matchesString(members["path"], conditionalPathRegexp)
	case "FIELD":
		return validConditionalField(members)
	case "COMPARISON":
		var operator string
		return json.Unmarshal(members["operator"], &operator) == nil && contains(conditionalOperators, operator) &&
			validConditionalNode(members["left"], count) && validConditionalNode(members["right"], count)
	case "GROUP":
		var operator string
		return json.Unmarshal(members["logicalOperator"], &operator) == nil && (operator == "AND" || operator == "OR") &&
			validConditionalList(members["children"], 1, count)
	case "NOT":
		return validConditionalNode(members["child"], count)
	default:
		return matchesString(members["functionName"], conditionalIdentifierRegexp) &&
			validConditionalList(members["arguments"], 0, count)
	}
}

func validConditionalField(members map[string]json.RawMessage) bool {
	var node conditionalFieldNode
	raw, err := json.Marshal(members)
	if err != nil || json.Unmarshal(raw, &node) != nil || node.Field == nil || *node.Field == "" {
		return false
	}
	return (node.Record == nil || conditionalIdentifierRegexp.MatchString(*node.Record)) &&
		(node.Relation == nil || *node.Relation != "") && (node.SubField == nil || *node.SubField != "")
}

func validConditionalList(raw json.RawMessage, least int, count *int) bool {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil || items == nil || len(items) < least {
		return false
	}
	for _, item := range items {
		if !validConditionalNode(item, count) {
			return false
		}
	}
	return true
}

func isScalar(raw json.RawMessage) bool {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	switch value.(type) {
	case string, float64, bool:
		return true
	}
	return false
}

func matchesString(raw json.RawMessage, pattern *regexp.Regexp) bool {
	var value string
	return json.Unmarshal(raw, &value) == nil && pattern.MatchString(value)
}

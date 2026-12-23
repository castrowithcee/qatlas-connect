package twentycrm

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConditionalRuleShape(t *testing.T) {
	variable := `{"type":"VARIABLE","path":"currentUser.name"}`
	valid := []string{
		variable,
		`{"type":"LITERAL","value":false}`,
		`{"type":"FIELD","fieldUniversalIdentifier":"abc","record":"record","isPreviousValue":true}`,
		`{"type":"COMPARISON","operator":"EQUAL","left":` + variable + `,"right":{"type":"LITERAL","value":1}}`,
		`{"type":"GROUP","logicalOperator":"AND","children":[{"type":"NOT","child":` + variable + `}]}`,
		`{"type":"FUNCTION_CALL","functionName":"isDefined","arguments":[]}`,
	}
	for _, rule := range valid {
		if !validConditionalRule(json.RawMessage(rule)) {
			t.Errorf("refused %s", rule)
		}
	}
	invalid := []string{
		`null`, `[]`, `"x"`, `{}`, `{"type":"OTHER"}`, `{"type":"LITERAL"}`, `{"type":"LITERAL","value":{}}`,
		`{"type":"VARIABLE","path":"a..b"}`, `{"type":"VARIABLE","path":"a","extra":1}`,
		`{"type":"FIELD"}`, `{"type":"FIELD","fieldUniversalIdentifier":""}`,
		`{"type":"COMPARISON","operator":"LIKE","left":` + variable + `,"right":` + variable + `}`,
		`{"type":"GROUP","logicalOperator":"AND","children":[]}`,
		`{"type":"GROUP","logicalOperator":"XOR","children":[` + variable + `]}`,
		`{"type":"NOT","child":null}`, `{"type":"FUNCTION_CALL","functionName":"isDefined"}`,
		`{"type":"GROUP","logicalOperator":"OR","children":[` + strings.Repeat(variable+",", conditionalRuleMaxNodes) +
			variable + `]}`,
	}
	for _, rule := range invalid {
		if validConditionalRule(json.RawMessage(rule)) {
			t.Errorf("accepted %.80s", rule)
		}
	}
}

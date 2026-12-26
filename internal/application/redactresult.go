package application

import (
	"encoding/json"
	"sort"
	"strconv"

	"github.com/castrowithcee/qatlas-kit/redact"
)

// redactResult replaces known secrets in the texts of a normalized result and in the member names the output
// schema does not name itself. A name of the schema stays, because a secret as ordinary as a user name could
// otherwise rename a field callers rely on.
func redactResult(redactor *redact.Redactor, schema json.RawMessage, value any) any {
	if redactor == nil {
		return value
	}
	// A schema that cannot be read names nothing; checking the result against it fails afterwards.
	var root any
	_ = json.Unmarshal(schema, &root)
	return redactValue(redactor, alternatives(nil, root), value)
}

// redactValue redacts value, which any of schemas may describe.
func redactValue(redactor *redact.Redactor, schemas []map[string]any, value any) any {
	switch value := value.(type) {
	case string:
		return redactor.Apply(value)
	case []any:
		var items []map[string]any
		for _, schema := range schemas {
			items = alternatives(items, schema["items"])
		}
		for i := range value {
			value[i] = redactValue(redactor, items, value[i])
		}
	case map[string]any:
		return redactMembers(redactor, schemas, value)
	}
	return value
}

func redactMembers(redactor *redact.Redactor, schemas []map[string]any, object map[string]any) map[string]any {
	redacted := make(map[string]any, len(object))
	var renamed []string
	for key, member := range object {
		var described []map[string]any
		named := false
		for _, schema := range schemas {
			properties, _ := schema["properties"].(map[string]any)
			if property, ok := properties[key]; ok {
				named = true
				described = alternatives(described, property)
			} else {
				described = alternatives(described, schema["additionalProperties"])
			}
		}
		object[key] = redactValue(redactor, described, member)
		if !named && redactor.Apply(key) != key {
			renamed = append(renamed, key)
			continue
		}
		redacted[key] = object[key]
	}
	// Numbered in a fixed order, so names that become equal keep all their values, alike in every call.
	sort.Strings(renamed)
	for _, key := range renamed {
		base := redactor.Apply(key)
		name := base
		for n := 2; ; n++ {
			if _, taken := redacted[name]; !taken {
				break
			}
			name = base + " (" + strconv.Itoa(n) + ")"
		}
		redacted[name] = object[key]
	}
	return redacted
}

// alternatives appends schema and every schema its anyOf offers to schemas. What is no schema object, such as
// a boolean additionalProperties, adds nothing.
func alternatives(schemas []map[string]any, schema any) []map[string]any {
	object, ok := schema.(map[string]any)
	if !ok {
		return schemas
	}
	schemas = append(schemas, object)
	choices, _ := object["anyOf"].([]any)
	for _, choice := range choices {
		schemas = alternatives(schemas, choice)
	}
	return schemas
}

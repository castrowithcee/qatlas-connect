package application

import (
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// cutText matches the text of a field that is cut without a _truncated member of its own.
var cutText = regexp.MustCompile(`, the first \d|\bcut at\b|\bbounded\b`)

// describedOnly narrows the field table of a tool with described fields to those and the top-level members
// of the result. Of the entry members it drops, it names the ones that carry untrusted data or can be cut,
// so that a selection by name alone still shows how to treat the value.
func describedOnly(d capability.Descriptor, fields []capability.Field) (shown []capability.Field, untrusted, cut []string) {
	if len(d.DescribedFields) == 0 {
		return fields, nil, nil
	}
	top := resultMembers(d.OutputSchema)
	texts := map[string]string{}
	list, members := resultList(d.OutputSchema)
	for _, field := range fields {
		// A row of an entry member is named either by the member alone or with the list, such as items[].id.
		name := strings.TrimPrefix(field.Name, list+"[].")
		texts[name] += field.Description
		if containsString(top, field.Name) || containsString(d.DescribedFields, name) {
			shown = append(shown, field)
		}
	}
	entries := parseSchema(d.OutputSchema).Properties[list].Items
	for _, name := range members {
		if containsString(d.DescribedFields, name) {
			continue
		}
		if strings.Contains(texts[name], "untrusted") {
			untrusted = append(untrusted, name)
		}
		if containsString(members, name+"_truncated") || holdsCutMarker(entries.Properties[name]) || cutText.MatchString(texts[name]) {
			cut = append(cut, name)
		}
	}
	return shown, untrusted, cut
}

// holdsCutMarker reports whether a value declares a _truncated member somewhere inside.
func holdsCutMarker(node *schemaNode) bool {
	if node == nil {
		return false
	}
	for name, member := range node.Properties {
		if strings.HasSuffix(name, "_truncated") || holdsCutMarker(member) {
			return true
		}
	}
	return holdsCutMarker(node.Items)
}

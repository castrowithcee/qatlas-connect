package dav

import "strings"

const (
	maxListEntries  = 20
	listItemSchema  = `{"type":"array","maxItems":20,"items":{"type":"string","minLength":1,"maxLength":`
	listSchemaClose = `}}`
)

// textList validates a list of at most 20 single-line entries, each trimmed and not empty. The caller's
// encoder escapes the list separator.
func textList(values []string, max int) ([]string, bool) {
	if len(values) > maxListEntries {
		return nil, false
	}
	var out []string
	for _, entry := range values {
		text, ok := ValidText(strings.TrimSpace(entry), max, false)
		if !ok || text == "" {
			return nil, false
		}
		out = append(out, text)
	}
	return out, true
}

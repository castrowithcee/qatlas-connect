package twentycrm

import "strings"

func metaOptionsSchema() string {
	colors := make([]string, len(metaTagColors))
	for i, color := range metaTagColors {
		colors[i] = `"` + color + `"`
	}
	return `{"type":"array","minItems":1,"maxItems":100,"items":` + metaOptionInSchema + strings.Join(colors, ",") +
		`]}},"required":["label","value"],"additionalProperties":false}}`
}

// metaOptionsPayload checks the options and returns the Twenty form. Positions follow the order given.
func metaOptionsPayload(options []metaOptionArg) ([]map[string]any, error) {
	if len(options) < 1 || len(options) > metaOptionsMax {
		return nil, invalidRequest("options must hold 1 through 100 entries")
	}
	values := map[string]bool{}
	payload := make([]map[string]any, 0, len(options))
	for i, option := range options {
		value, label := option.Value, option.Label
		if !metaOptionValueRegexp.MatchString(value) || values[value] ||
			!validMetaLabel(&label) || (option.ID != "" && !validUUID(option.ID)) ||
			(option.Color != "" && !contains(metaTagColors, option.Color)) {
			return nil, invalidRequest("every option needs a distinct value of letters, digits, and underscores, " +
				"a label, and optionally an option id and a known color")
		}
		values[value] = true
		color := option.Color
		if color == "" {
			color = "gray"
		}
		entry := map[string]any{"label": label, "value": value, "color": color, "position": i}
		if option.ID != "" {
			entry["id"] = option.ID
		}
		payload = append(payload, entry)
	}
	return payload, nil
}

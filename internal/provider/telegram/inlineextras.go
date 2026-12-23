package telegram

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

var startParameter = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// inlineButton is an InlineQueryResultsButton limited to a deep link; a web app is not offered.
type inlineButton struct {
	Text           string `json:"text"`
	StartParameter string `json:"start_parameter"`
}

// withInlineExtras adds the result preview members and the button to the input schema and arguments of d.
func withInlineExtras(d capability.Descriptor) capability.Descriptor {
	d.InputSchema = addProperties(d.InputSchema, `"button":{"type":"object","properties":{`+
		`"text":{"type":"string","minLength":1,"maxLength":64},`+
		`"start_parameter":{"type":"string","pattern":"^[A-Za-z0-9_-]{1,64}$"}},`+
		`"required":["text","start_parameter"],"additionalProperties":false},`)
	d.InputSchema = addItemProperties(d.InputSchema, `"disable_link_preview":{"type":"boolean"},`+
		`"link_preview_options":`+linkPreviewSchema+`,`)
	d.Arguments = slices.Concat(d.Arguments, []capability.Argument{{Name: "button",
		Description: "Button above the results with text of 1 through 64 characters and start_parameter of 1 through " +
			"64 letters, digits, _ or -, sent to the bot as /start in a private chat"}})
	return d
}

func checkInlineButton(b *inlineButton) error {
	if b == nil || (validRunes(b.Text, 1, maxButtonText) && startParameter.MatchString(b.StartParameter)) {
		return nil
	}
	return &provider.InvalidRequestError{Message: "button needs a text of 1 through 64 characters and a " +
		"start_parameter of 1 through 64 letters, digits, _ or -"}
}

func checkInlinePreviews(results []inlineResultArgs) error {
	for _, r := range results {
		if err := checkLinkPreview(r.DisableLinkPreview, r.LinkPreview); err != nil {
			return err
		}
	}
	return nil
}

// addItemProperties puts properties into the item object of the first array property of schema.
func addItemProperties(schema json.RawMessage, properties string) json.RawMessage {
	const items = `"items":{"type":"object","properties":{`
	return json.RawMessage(strings.Replace(string(schema), items, items+properties, 1))
}

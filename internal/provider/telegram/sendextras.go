package telegram

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// sendFeature selects which of the shared send options a tool offers.
type sendFeature uint

const (
	xTopic sendFeature = 1 << iota
	xEphemeral
	xEffect
	xSuggested
	xKeyboard
	// xReplyTo offers reply_to_message_id to a tool that did not have it yet.
	xReplyTo
	// xQuote offers the quote and allow_sending_without_reply members of the reply.
	xQuote
	xChecklistTask

	// mediaExtras are the options of the single-file media and sticker sends.
	mediaExtras = xTopic | xEphemeral | xEffect | xSuggested | xKeyboard | xQuote
	// messageExtras are the options of the sends that already had their keyboard or have none.
	messageExtras = xTopic | xEphemeral | xEffect | xSuggested | xQuote
)

const (
	quoteEntitySchema = `{"type":"object","properties":{"type":{"type":"string","enum":["bold","italic",` +
		`"underline","strikethrough","spoiler","custom_emoji","date_time"]},"offset":{"type":"integer","minimum":0},` +
		`"length":{"type":"integer","minimum":1},"custom_emoji_id":{"type":"string","minLength":1,"maxLength":20},` +
		`"unix_time":{"type":"integer"},"date_time_format":{"type":"string","maxLength":16}},` +
		`"required":["type","offset","length"],"additionalProperties":false}`
	ephemeralSchema = `{"type":"object","properties":{"receiver_user_id":{"type":"integer","minimum":1},` +
		`"callback_ref":{"type":"string","minLength":1,"maxLength":2048}},"additionalProperties":false}`
	suggestedPostSchema = `{"type":"object","properties":{"price":{"type":"object","properties":{` +
		`"currency":{"type":"string","enum":["XTR","TON"]},"amount":{"type":"integer","minimum":5,` +
		`"maximum":10000000000000}},"required":["currency","amount"],"additionalProperties":false},` +
		`"send_date":{"type":"integer","minimum":1}},"additionalProperties":false}`
)

// sendOptionList is the only place that spells the schema and the description of a shared send option.
var sendOptionList = []struct {
	feature             sendFeature
	name, schema, usage string
}{
	{xTopic, "direct_messages_topic_id", `{"type":"integer","minimum":1}`,
		"Topic of a channel direct messages chat to send into; required there, not with message_thread_id"},
	{xEphemeral, "ephemeral_message_parameters", ephemeralSchema,
		"Show the message to one user only: receiver_user_id, a current member of the chat, and/or callback_ref " +
			"of a button press in this chat from telegram.updates.list"},
	{xEffect, "message_effect_id", `{"type":"string","minLength":1,"maxLength":64}`,
		"Identifier of a message effect; private chats only"},
	{xSuggested, "suggested_post_parameters", suggestedPostSchema,
		"Send as a suggested post in a channel direct messages chat: optional price with currency XTR (amount 5 " +
			"through 100000) or TON (nanograms, 10000000 through 10000000000000) and optional send_date, Unix time " +
			"300 seconds through 30 days ahead"},
	{xKeyboard, "inline_keyboard", keyboardSchema, keyboardArgument},
	{xReplyTo, "reply_to_message_id", `{"type":"integer","minimum":1}`, "Message of the same chat to reply to"},
	{xQuote, "quote", `{"type":"string","minLength":1,"maxLength":1024}`,
		"Exact part of the replied message to quote; needs reply_to_message_id"},
	{xQuote, "quote_parse_mode", `{"type":"string","enum":["HTML","MarkdownV2"]}`,
		"Formatting of quote; not with quote_entities"},
	{xQuote, "quote_entities", `{"type":"array","maxItems":100,"items":` + quoteEntitySchema + `}`,
		"Entities of quote with type, offset, and length in UTF-16 code units; not with quote_parse_mode"},
	{xQuote, "quote_position", `{"type":"integer","minimum":0}`,
		"Position of the quote in the replied message in UTF-16 code units"},
	{xQuote, "allow_sending_without_reply", `{"type":"boolean"}`,
		"Send even when the replied message is not found; needs reply_to_message_id"},
	{xChecklistTask, "checklist_task_id", `{"type":"integer","minimum":1}`,
		"Checklist task of the replied message to reply to; needs reply_to_message_id"},
}

// withExtras adds the selected shared options to the input schema and arguments of d and, for a tool that can
// send ephemeral messages, their identifier to its output.
func withExtras(features sendFeature, d capability.Descriptor) capability.Descriptor {
	var properties strings.Builder
	var arguments []capability.Argument
	for _, o := range sendOptionList {
		if features&o.feature == 0 {
			continue
		}
		properties.WriteString(`"` + o.name + `":` + o.schema + `,`)
		arguments = append(arguments, capability.Argument{Name: o.name, Description: o.usage})
	}
	d.InputSchema = addProperties(d.InputSchema, properties.String())
	d.Arguments = slices.Concat(d.Arguments, arguments)
	if features&xEphemeral != 0 {
		d.OutputSchema = addProperties(d.OutputSchema, `"ephemeral_message_id":{"type":"integer"},`)
		d.Fields = slices.Concat(d.Fields, []capability.Field{{Name: "ephemeral_message_id",
			Description: "Identifier of an ephemeral message, whose message_id is 0"}})
	}
	return d
}

// addProperties puts properties, each ending in a comma, at the head of the first property list of schema.
func addProperties(schema json.RawMessage, properties string) json.RawMessage {
	return json.RawMessage(strings.Replace(string(schema), `"properties":{`, `"properties":{`+properties, 1))
}

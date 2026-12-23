package telegram

import (
	"context"
	"encoding/json"
	"strconv"
)

type ephemeralWire struct {
	ReceiverUserID  int64  `json:"receiver_user_id,omitempty"`
	CallbackQueryID string `json:"callback_query_id,omitempty"`
}

// wireExtras are the shared members of a send request. It is embedded after the members a tool always had, so
// a request without them keeps its bytes.
type wireExtras struct {
	DirectMessagesTopicID int64          `json:"direct_messages_topic_id,omitempty"`
	Ephemeral             *ephemeralWire `json:"ephemeral_message_parameters,omitempty"`
	MessageEffectID       string         `json:"message_effect_id,omitempty"`
	SuggestedPost         *suggestedPost `json:"suggested_post_parameters,omitempty"`
	ReplyMarkup           *replyMarkup   `json:"reply_markup,omitempty"`
}

// wire maps the shared options to their request members. A receiver must be a current member of the chat, as
// for every user ID whose data a tool touches.
func (c *Client) wire(ctx context.Context, e sendExtras, k keyboard) (wireExtras, error) {
	out := wireExtras{DirectMessagesTopicID: e.DirectMessagesTopicID, MessageEffectID: e.MessageEffectID,
		SuggestedPost: e.SuggestedPost, ReplyMarkup: markupOf(k)}
	if e.Ephemeral == nil {
		return out, nil
	}
	out.Ephemeral = &ephemeralWire{ReceiverUserID: e.Ephemeral.ReceiverUserID}
	if e.Ephemeral.CallbackRef != "" {
		if e.callback == nil {
			return out, providerError("check reference", "the reference was not checked")
		}
		id, err := c.checkRef(*e.callback)
		if err != nil {
			return out, err
		}
		out.Ephemeral.CallbackQueryID = id
	}
	if e.Ephemeral.ReceiverUserID != 0 {
		return out, c.requireUserMember(ctx, e.Ephemeral.ReceiverUserID)
	}
	return out, nil
}

// members are the set members of w by their Bot API name, with a text as it is and everything else as JSON.
func (w wireExtras) members() []field {
	var out []field
	add := func(name string, value any) {
		// Every value is a plain struct or number, which always encodes.
		encoded, _ := json.Marshal(value)
		out = append(out, field{name, string(encoded)})
	}
	if w.DirectMessagesTopicID != 0 {
		out = append(out, field{"direct_messages_topic_id", strconv.FormatInt(w.DirectMessagesTopicID, 10)})
	}
	if w.Ephemeral != nil {
		add("ephemeral_message_parameters", w.Ephemeral)
	}
	if w.MessageEffectID != "" {
		out = append(out, field{"message_effect_id", w.MessageEffectID})
	}
	if w.SuggestedPost != nil {
		add("suggested_post_parameters", w.SuggestedPost)
	}
	if w.ReplyMarkup != nil {
		add("reply_markup", w.ReplyMarkup)
	}
	return out
}

// addTo is members for a request built as a map.
func (w wireExtras) addTo(body map[string]any) {
	encoded, _ := json.Marshal(w)
	var members map[string]json.RawMessage
	_ = json.Unmarshal(encoded, &members)
	for name, value := range members {
		body[name] = value
	}
}

// sentHead identifies a sent message. An ephemeral message has message_id 0 and its own identifier.
type sentHead struct {
	MessageID          int64 `json:"message_id"`
	EphemeralMessageID int64 `json:"ephemeral_message_id"`
	Date               int64 `json:"date"`
}

func (h sentHead) out() (map[string]any, bool) {
	if h.Date <= 0 || h.MessageID < 0 || (h.MessageID == 0 && h.EphemeralMessageID <= 0) {
		return nil, false
	}
	out := map[string]any{"message_id": h.MessageID, "date": h.Date}
	if h.EphemeralMessageID > 0 {
		out["ephemeral_message_id"] = h.EphemeralMessageID
	}
	return out, true
}

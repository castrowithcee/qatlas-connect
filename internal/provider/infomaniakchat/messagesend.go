package infomaniakchat

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var messagesSend = capability.Descriptor{
	ID:      Provider + ".messages.send",
	Version: 2,
	Title:   "Send an Infomaniak kChat message",
	Description: "Send exactly one confirmed message (kChat renders Markdown and mentions such as @channel) to a " +
		"channel this connection may reach, or, with root_id, one confirmed reply to an existing thread of that " +
		"channel. With file_ids it attaches own, not yet attached uploads of files.upload to the message; the text " +
		"may then be left out",
	Tags: []string{"infomaniak", "kchat", "messages", "send", "reply"},
	Risk: capability.Risk{
		Effect: capability.EffectCreate, Idempotency: capability.IdempotencyNonIdempotent,
		Confirmation: capability.ConfirmationRequired, OpenWorld: true, DataSensitivity: dataSensitivity,
	},
	Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` +
		`"channel_id":` + idSchema + `,"text":` + messageTextSchema + `,"root_id":` + idSchema + `,` +
		`"file_ids":{"type":"array","minItems":1,"maxItems":` + itoa(maxMessageFiles) + `,"uniqueItems":true,` +
		`"items":` + idSchema + `},"priority":{"type":"string","enum":["","important","urgent"]},` +
		`"requested_ack":{"type":"boolean"},"props":{"type":"object","maxProperties":` + itoa(freeObjectEntries) + `}},` +
		`"required":["channel_id"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` +
		`"id":` + idSchema + `,"channel_id":` + idSchema + `,"root_id":` + idSchema + `,"created_at":{"type":"string"}},` +
		`"required":["id","channel_id","created_at"],"additionalProperties":false}`),
	Arguments: []capability.Argument{
		channelIDArgument,
		{Name: "text", Description: "Message text, from 1 through " + itoa(maxMessageLength) +
			" characters; required unless file_ids is given"},
		{Name: "root_id", Description: "Identifier of the thread root to reply to; the root must belong to channel_id"},
		{Name: "file_ids", Description: "1 to " + itoa(maxMessageFiles) + " distinct file_id values of files.upload " +
			"to attach; each must be an unattached upload of this token's own user to channel_id"},
		{Name: "priority", Description: "important or urgent; empty for a normal message; excludes root_id"},
		{Name: "requested_ack", Description: "true requests acknowledgements; excludes root_id; kChat decides " +
			"whether the plan allows it"},
		{Name: "props", Description: "Free properties stored with the message, at most " + itoa(freeObjectBytes>>10) +
			" KiB, " + itoa(freeObjectEntries) + " entries per object or list, " + itoa(freeObjectDepth) +
			" levels, " + itoa(freeObjectText) + " bytes per text; attachments must be a list without actions; " +
			"keys for sender, notification, system references, or interactive blocks are refused"},
	},
	Fields: []capability.Field{
		{Name: "id", Description: "Identifier of the sent message"},
		{Name: "channel_id", Description: "Channel the message was sent to"},
		{Name: "root_id", Description: "Thread root the message replied to, when it was a reply"},
		{Name: "created_at", Description: "Send time, normalised to RFC 3339 in UTC"},
	},
	Examples: []capability.Example{{
		Description: "Send one message to a channel of a bound team",
		Arguments:   json.RawMessage(`{"channel_id":"abc123channel00000000000000","text":"Deployment finished"}`),
	}, {
		Description: "Send a message with an uploaded file",
		Arguments: json.RawMessage(`{"channel_id":"abc123channel00000000000000","text":"Report attached",` +
			`"file_ids":["abc123file00000000000000000"]}`),
	}, {
		Description: "Send an urgent message that asks for acknowledgements",
		Arguments: json.RawMessage(`{"channel_id":"abc123channel00000000000000","text":"Server down",` +
			`"priority":"urgent","requested_ack":true}`),
	}},
}

// SentMessage is the answer of one confirmed send.
type SentMessage struct {
	ID        string `json:"id"`
	ChannelID string `json:"channel_id"`
	RootID    string `json:"root_id,omitempty"`
	CreatedAt string `json:"created_at"`
}

type messagesSendArguments struct {
	ChannelID string   `json:"channel_id"`
	Text      string   `json:"text"`
	RootID    string   `json:"root_id"`
	FileIDs   []string `json:"file_ids"`

	Priority     string          `json:"priority"`
	RequestedAck bool            `json:"requested_ack"`
	Props        json.RawMessage `json:"props"`
}

// messageExtras are the optional parts of a new message beyond its text, root, and files.
type messageExtras struct {
	priority     string
	requestedAck bool
	props        map[string]any
}

func invokeMessagesSend(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "send message"
	var input messagesSendArguments
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, providerError(op, "the validated arguments could not be read")
	}
	if err := selectChannel(resolved, input.ChannelID); err != nil {
		return nil, err
	}
	if input.RootID != "" && !validMattermostID(input.RootID) {
		return nil, invalidRequest("root_id must be a kChat-style identifier")
	}
	if err := checkFileIDs(input.FileIDs); err != nil {
		return nil, err
	}
	if (len(input.FileIDs) == 0 || input.Text != "") && !validMessageText(input.Text) {
		return nil, invalidRequest("text must be 1 to " + itoa(maxMessageLength) +
			" characters without unsupported control characters, unless file_ids is given")
	}
	extras, err := parseMessageExtras(&input)
	if err != nil {
		return nil, err
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	if err := client.verifyChannelScope(ctx, op, input.ChannelID); err != nil {
		return nil, err
	}
	if err := client.verifyReplyRoot(ctx, op, input.ChannelID, input.RootID); err != nil {
		return nil, err
	}
	if err := client.verifyOwnUploads(ctx, op, input.ChannelID, input.FileIDs); err != nil {
		return nil, err
	}
	return client.SendMessage(ctx, input.ChannelID, input.Text, input.RootID, extras, input.FileIDs...)
}

// parseMessageExtras validates priority, requested_ack, and props locally. kChat takes a priority and an
// acknowledgement request for a thread root only.
func parseMessageExtras(input *messagesSendArguments) (messageExtras, error) {
	extras := messageExtras{priority: input.Priority, requestedAck: input.RequestedAck}
	if input.RootID != "" && (extras.priority != "" || extras.requestedAck) {
		return messageExtras{}, invalidRequest("priority and requested_ack exclude root_id; a reply has neither")
	}
	props, err := parseProps(input.Props)
	if err != nil {
		return messageExtras{}, err
	}
	extras.props = props
	return extras, nil
}

// reservedProps let a message pose as another sender, change who is notified, claim references kChat sets
// itself, or carry interactive blocks that make kChat call an address.
var reservedProps = []string{
	"from_webhook", "from_bot", "from_oauth_app", "from_plugin", "override_username", "override_icon_url",
	"override_icon_emoji", "webhook_display_name", "ai_generated_by", "ai_generated_by_username",
	"force_notification", "silent_notification", "add_channel_member", "channel_mentions", "previewed_post",
	"mm_blocks", "mm_blocks_actions", "blocks", "cards", "app_bindings",
}

// parseProps returns the props to send, held to the bounds the message tools read them with, so what is
// written can be read back.
func parseProps(raw json.RawMessage) (map[string]any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	tooLarge := invalidRequest("props exceeds its bounds on size, entries, depth, or text length")
	if _, within := boundedFreeObject(raw); !within {
		return nil, tooLarge
	}
	var props map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&props) != nil {
		return nil, invalidRequest("props must be an object")
	}
	// Null members count here, unlike in the reading bound.
	if encoded, err := json.Marshal(props); err != nil || len(encoded) > freeObjectBytes {
		return nil, tooLarge
	}
	for key, value := range props {
		for _, reserved := range reservedProps {
			if strings.EqualFold(key, reserved) {
				return nil, invalidRequest("props must not set " + reserved)
			}
		}
		if _, list := value.([]any); strings.EqualFold(key, "attachments") && !list {
			return nil, invalidRequest("props.attachments must be a list")
		}
	}
	if callsAddress(props) {
		return nil, invalidRequest("props must not hold actions or integration")
	}
	return props, nil
}

// callsAddress reports a member, at any depth, that declares an interactive action. kChat matches these names
// without regard to case.
func callsAddress(value any) bool {
	switch v := value.(type) {
	case []any:
		return slices.ContainsFunc(v, callsAddress)
	case map[string]any:
		for key, item := range v {
			if strings.EqualFold(key, "actions") || strings.EqualFold(key, "integration") || callsAddress(item) {
				return true
			}
		}
	}
	return false
}

// verifyReplyRoot confirms that the named thread root, if any, belongs to the channel.
func (c *Client) verifyReplyRoot(ctx context.Context, op, channelID, rootID string) error {
	if rootID == "" {
		return nil
	}
	var root postJSON
	if err := c.do(ctx, op, http.MethodGet, "/api/v4/posts/"+url.PathEscape(rootID), nil, nil, &root,
		false); err != nil {
		return err
	}
	if root.ChannelID != channelID {
		return invalidRequest("root_id does not belong to channel_id")
	}
	return nil
}

// maxMessageFiles bounds the files attached to one message.
const maxMessageFiles = 10

// checkFileIDs validates the attachment identifiers locally: 1 to maxMessageFiles distinct kChat IDs, or none.
func checkFileIDs(ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > maxMessageFiles {
		return invalidRequest("file_ids takes at most " + itoa(maxMessageFiles) + " files")
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !validMattermostID(id) {
			return invalidRequest("file_ids must be kChat-style identifiers")
		}
		if seen[id] {
			return invalidRequest("file_ids must be distinct")
		}
		seen[id] = true
	}
	return nil
}

// verifyOwnUploads makes sure every file is an upload of the token's own user that no message holds yet and
// that, when kChat reports its channel, was made for the target channel. Any other file, even one of a
// bound channel, is refused without naming it, so a message never attaches someone else's file.
func (c *Client) verifyOwnUploads(ctx context.Context, op, channelID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	own, err := c.ownUserID(ctx, op)
	if err != nil {
		return err
	}
	for _, id := range ids {
		var info fileJSON
		if err := c.do(ctx, op, http.MethodGet, "/api/v4/files/"+url.PathEscape(id)+"/info", nil, nil, &info,
			false); err != nil {
			return err
		}
		if info.ID != id {
			return &provider.Error{Class: provider.ClassInvalidResponse, Op: op,
				Message: "kChat returned a different file than the one requested"}
		}
		if info.DeleteAt > 0 || info.UserID != own || info.PostID != "" ||
			(info.ChannelID != "" && info.ChannelID != channelID) {
			return invalidRequest("file_ids must name own, unattached uploads for channel_id")
		}
	}
	return nil
}

// SendMessage sends exactly one message, once, and never repeats it: a failure after the request may have
// reached kChat says so instead, see the uncertain suffix (*Client).do adds for a change request.
func (c *Client) SendMessage(ctx context.Context, channelID, text, rootID string,
	extras messageExtras, fileIDs ...string) (*SentMessage, error) {
	const op = "send message"
	body := map[string]any{"channel_id": channelID, "message": text}
	if len(fileIDs) > 0 {
		body["file_ids"] = fileIDs
	}
	if rootID != "" {
		body["root_id"] = rootID
	}
	if extras.priority != "" || extras.requestedAck {
		priority := map[string]any{"priority": extras.priority}
		if extras.requestedAck {
			priority["requested_ack"] = true
		}
		body["metadata"] = map[string]any{"priority": priority}
	}
	if len(extras.props) > 0 {
		body["props"] = extras.props
	}
	var post postJSON
	if err := c.do(ctx, op, http.MethodPost, "/api/v4/posts", nil, body, &post, true); err != nil {
		return nil, err
	}
	if post.ID == "" || post.ChannelID != channelID || (rootID != "" && post.RootID != rootID) {
		return nil, &provider.Error{Class: provider.ClassInvalidResponse, Op: op,
			Message: "kChat returned an invalid response" + uncertain}
	}
	sent := &SentMessage{ID: post.ID, ChannelID: post.ChannelID, CreatedAt: msToRFC3339(post.CreateAt)}
	if post.RootID != "" {
		sent.RootID = post.RootID
	}
	return sent, nil
}

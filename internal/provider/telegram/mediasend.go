package telegram

import (
	"context"
	"encoding/json"
	"strconv"
)

// sendLivePhoto performs exactly one multipart request of sendLivePhoto: the video as live_photo and the still
// image as photo, each as a file part or, for a reference, as a file_id form field.
func (c *Client) sendLivePhoto(ctx context.Context, video, still mediaItem, o mediaOptions) (map[string]any, error) {
	const op = "send live photo"
	if c.target == "" {
		return nil, providerError(op, "no chat was selected")
	}
	if video.kind != kindLivePhoto || still.kind != kindLiveStill {
		return nil, providerError(op, "the media kind is not supported")
	}
	s := spec{op: op, method: kindSpecs[kindLivePhoto].method, limit: defaultResponseBytes}
	extras, err := c.wire(ctx, o.sendExtras, o.InlineKeyboard)
	if err != nil {
		return nil, err
	}
	fields := append(c.commonFields(o), extras.members()...)
	var files []filePart
	for _, item := range []mediaItem{video, still} {
		name := kindSpecs[item.kind].field
		if item.fileID != "" {
			fields = append(fields, field{name, item.fileID})
		} else {
			files = append(files, filePart{field: name, name: item.name, data: item.data})
		}
	}
	fields = append(append(fields, o.captionFields()...), o.detailFields()...)
	client := c
	if files != nil {
		client = c.withUploadTimeout()
	}
	raw, err := client.callMultipart(ctx, s, fields, files)
	if err != nil {
		return nil, err
	}
	sent, ok := c.parseSent(raw, kindLivePhoto)
	if !ok {
		return nil, withUncertainty(spec{}, invalidResponse(op))
	}
	return sent, nil
}

// commonFields are the plain form fields every multipart media request carries.
func (c *Client) commonFields(o mediaOptions) []field {
	fields := []field{{"chat_id", c.target}}
	if o.ReplyToMessageID > 0 {
		reply, _ := json.Marshal(replyTo(o.ReplyToMessageID, o.replyExtras))
		fields = append(fields, field{"reply_parameters", string(reply)})
	}
	if o.MessageThreadID > 0 {
		fields = append(fields, field{"message_thread_id", strconv.FormatInt(o.MessageThreadID, 10)})
	}
	if o.DisableNotification {
		fields = append(fields, field{"disable_notification", "true"})
	}
	if o.ProtectContent {
		fields = append(fields, field{"protect_content", "true"})
	}
	return fields
}

// captionFields are the caption members of a multipart media request.
func (o mediaOptions) captionFields() []field {
	if o.Caption == "" {
		return nil
	}
	if o.ParseMode == "" {
		return []field{{"caption", o.Caption}}
	}
	return []field{{"caption", o.Caption}, {"parse_mode", o.ParseMode}}
}

// addTo sets the members of a single-file request that sends a reference.
func (o mediaOptions) addTo(body map[string]any) {
	if o.Caption != "" {
		body["caption"] = o.Caption
		if o.ParseMode != "" {
			body["parse_mode"] = o.ParseMode
		}
	}
	if o.ReplyToMessageID > 0 {
		body["reply_parameters"] = replyTo(o.ReplyToMessageID, o.replyExtras)
	}
	if o.MessageThreadID > 0 {
		body["message_thread_id"] = o.MessageThreadID
	}
	if o.DisableNotification {
		body["disable_notification"] = true
	}
	if o.ProtectContent {
		body["protect_content"] = true
	}
}

// postAlbum performs the one sendMediaGroup request, as JSON when every item is a reference.
func (c *Client) postAlbum(ctx context.Context, s spec, media []inputMedia, files []filePart,
	o mediaOptions) (json.RawMessage, error) {
	extras, err := c.wire(ctx, o.sendExtras, nil)
	if err != nil {
		return nil, err
	}
	if files == nil {
		return c.call(ctx, s, struct {
			ChatID              string           `json:"chat_id"`
			Media               []inputMedia     `json:"media"`
			ReplyParameters     *replyParameters `json:"reply_parameters,omitempty"`
			MessageThreadID     int64            `json:"message_thread_id,omitempty"`
			DisableNotification bool             `json:"disable_notification,omitempty"`
			ProtectContent      bool             `json:"protect_content,omitempty"`
			wireExtras
		}{c.target, media, replyTo(o.ReplyToMessageID, o.replyExtras), o.MessageThreadID, o.DisableNotification,
			o.ProtectContent, extras})
	}
	encoded, err := json.Marshal(media)
	if err != nil {
		return nil, providerError(s.op, "the request could not be encoded")
	}
	fields := append(c.commonFields(o), extras.members()...)
	return c.withUploadTimeout().callMultipart(ctx, s, append(fields, field{"media", string(encoded)}), files)
}

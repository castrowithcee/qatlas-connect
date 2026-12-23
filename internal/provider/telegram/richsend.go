package telegram

import (
	"context"
	"encoding/json"
	"strconv"
)

// sendRich performs exactly one sendRichMessage request. A local file is uploaded as a multipart part that its
// block names with attach://; a reference contributes the verified file identifier of its own chat.
func (c *Client) sendRich(ctx context.Context, message richMessage, slots []map[string]any, items []mediaItem,
	o richSendOptions) (map[string]any, error) {
	if c.target == "" {
		return nil, providerError(richOp, "no chat was selected")
	}
	if len(slots) != len(items) {
		return nil, providerError(richOp, "the media of the message could not be matched")
	}
	var files []filePart
	for i, item := range items {
		if item.fileID != "" {
			slots[i]["media"] = item.fileID
			continue
		}
		part := "file" + strconv.Itoa(i)
		slots[i]["media"] = "attach://" + part
		files = append(files, filePart{field: part, name: item.name, data: item.data})
	}
	s := spec{op: richOp, method: "sendRichMessage", limit: defaultResponseBytes}
	extras, err := c.wire(ctx, o.sendExtras, nil)
	if err != nil {
		return nil, err
	}
	var raw json.RawMessage
	if files == nil {
		body := struct {
			ChatID              string           `json:"chat_id"`
			RichMessage         richMessage      `json:"rich_message"`
			ReplyParameters     *replyParameters `json:"reply_parameters,omitempty"`
			MessageThreadID     int64            `json:"message_thread_id,omitempty"`
			DisableNotification bool             `json:"disable_notification,omitempty"`
			ProtectContent      bool             `json:"protect_content,omitempty"`
			wireExtras
		}{ChatID: c.target, RichMessage: message, MessageThreadID: o.MessageThreadID,
			DisableNotification: o.DisableNotification, ProtectContent: o.ProtectContent,
			ReplyParameters: replyTo(o.ReplyToMessageID, o.replyExtras), wireExtras: extras}
		raw, err = c.call(ctx, s, body)
	} else {
		encoded, marshalErr := json.Marshal(message)
		if marshalErr != nil {
			return nil, providerError(richOp, "the request could not be encoded")
		}
		fields := append(c.commonFields(mediaOptions{ReplyToMessageID: o.ReplyToMessageID,
			MessageThreadID: o.MessageThreadID, DisableNotification: o.DisableNotification,
			ProtectContent: o.ProtectContent, sendExtras: o.sendExtras}), extras.members()...)
		fields = append(fields, field{"rich_message", string(encoded)})
		raw, err = c.withUploadTimeout().callMultipart(ctx, s, fields, files)
	}
	if err != nil {
		return nil, err
	}
	var result sentHead
	decoded := json.Unmarshal(raw, &result)
	sent, ok := result.out()
	if decoded != nil || !ok {
		return nil, withUncertainty(spec{}, invalidResponse(richOp))
	}
	return sent, nil
}

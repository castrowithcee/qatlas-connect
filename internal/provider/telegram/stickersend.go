package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

type stickerOptions struct {
	Emoji               string   `json:"emoji"`
	ReplyToMessageID    int64    `json:"reply_to_message_id"`
	MessageThreadID     int64    `json:"message_thread_id"`
	DisableNotification bool     `json:"disable_notification"`
	ProtectContent      bool     `json:"protect_content"`
	InlineKeyboard      keyboard `json:"inline_keyboard"`
	sendExtras
}

func (o stickerOptions) mediaOptions() mediaOptions {
	return mediaOptions{ReplyToMessageID: o.ReplyToMessageID, MessageThreadID: o.MessageThreadID,
		DisableNotification: o.DisableNotification, ProtectContent: o.ProtectContent,
		InlineKeyboard: o.InlineKeyboard, sendExtras: o.sendExtras}
}

func invokeStickersSend(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	return invokeStickersSendWith(ctx, resolved, secrets, red, raw, nil)
}

type stickerArguments struct {
	Chat string `json:"chat"`
	mediaSource
	stickerOptions
}

// validate checks what the arguments show without the connection.
func (a stickerArguments) validate(op string) error {
	hasPath, hasRef := a.LocalPath != nil, a.FileRef != ""
	switch {
	case hasPath == hasRef:
		return providerError(op, "exactly one of local_path and file_ref is required")
	case a.ReplyToMessageID < 0 || a.MessageThreadID < 0:
		return providerError(op, "the reply and topic identifiers must be positive")
	case hasRef && a.Emoji != "":
		return providerError(op, "emoji applies only to a local file")
	case a.Emoji != "" && (!utf8.ValidString(a.Emoji) || utf8.RuneCountInString(a.Emoji) > maxStickerEmoji):
		return providerError(op, "the emoji is not supported")
	}
	return nil
}

// openSticker opens the local sticker file after its format and size checks.
func openSticker(ctx context.Context, resolved *config.Resolved, op, path string) (localfile.UploadFile, error) {
	if _, ok := stickerFormatOf(path); !ok {
		return nil, providerError(op, "a sticker file must end in .webp, .tgs, or .webm")
	}
	upload, err := localfile.OpenUpload(ctx, resolved, path)
	if err != nil {
		return nil, err
	}
	if upload.FileSize() > maxStickerBytes {
		_ = upload.Close()
		return nil, providerError(op, "a sticker file is larger than 512 KB")
	}
	return upload, nil
}

func invokeStickersSendWith(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage, httpClient *http.Client) (any, error) {
	const op = "send sticker"
	var arguments stickerArguments
	if err := decodeStrict(raw, &arguments); err != nil {
		return nil, providerError(op, "the validated arguments could not be read")
	}
	if err := arguments.validate(op); err != nil {
		return nil, err
	}
	if resolved == nil {
		return nil, providerError(op, "no connection was selected")
	}
	chat, binding, err := selectThread(resolved, arguments.Chat, "chat", &arguments.MessageThreadID,
		arguments.ReplyToMessageID)
	if err != nil {
		return nil, err
	}
	if err := arguments.check(resolved, sendPlace{chat, binding, arguments.MessageThreadID,
		arguments.ReplyToMessageID}, arguments.InlineKeyboard); err != nil {
		return nil, err
	}
	var (
		ref    parsedRef
		upload localfile.UploadFile
	)
	if arguments.FileRef != "" {
		if ref, err = parseRef(resolved, refFile, arguments.FileRef); err != nil {
			return nil, err
		}
		// A sticker of the read tools is bound to the bot; anything else must come from the selected chat.
		if ref.binding != binding && ref.binding != botTarget {
			return nil, providerError(op, stickerRefBindingErrorText)
		}
	} else {
		if upload, err = openSticker(ctx, resolved, op, *arguments.LocalPath); err != nil {
			return nil, err
		}
		defer upload.Close()
	}
	client, err := openSelected(ctx, resolved, secrets, red, chat, binding, httpClient)
	if err != nil {
		return nil, err
	}
	return client.loadSticker(ctx, ref, upload, arguments.stickerOptions)
}

// loadSticker resolves the reference, or reads the local file when upload is set, and sends the sticker.
func (c *Client) loadSticker(ctx context.Context, ref parsedRef, upload localfile.UploadFile,
	o stickerOptions) (map[string]any, error) {
	if upload == nil {
		id, err := c.checkRef(ref)
		if err != nil {
			return nil, err
		}
		return c.sendSticker(ctx, mediaItem{fileID: id}, o)
	}
	data, err := provider.ReadUpload(ctx, upload)
	if err != nil {
		return nil, err
	}
	return c.sendSticker(ctx, mediaItem{name: neutralName(0, 1, upload.FileName()), data: data}, o)
}

// sendSticker performs exactly one sendSticker request; the answer is reduced to message_id and date.
func (c *Client) sendSticker(ctx context.Context, item mediaItem, o stickerOptions) (map[string]any, error) {
	const op = "send sticker"
	if c.target == "" {
		return nil, providerError(op, "no chat was selected")
	}
	s := spec{op: op, method: "sendSticker", limit: defaultResponseBytes}
	extras, err := c.wire(ctx, o.sendExtras, o.InlineKeyboard)
	if err != nil {
		return nil, err
	}
	var raw json.RawMessage
	if item.fileID != "" {
		body := struct {
			ChatID              string           `json:"chat_id"`
			Sticker             string           `json:"sticker"`
			ReplyParameters     *replyParameters `json:"reply_parameters,omitempty"`
			MessageThreadID     int64            `json:"message_thread_id,omitempty"`
			DisableNotification bool             `json:"disable_notification,omitempty"`
			ProtectContent      bool             `json:"protect_content,omitempty"`
			wireExtras
		}{ChatID: c.target, Sticker: item.fileID, MessageThreadID: o.MessageThreadID,
			DisableNotification: o.DisableNotification, ProtectContent: o.ProtectContent,
			ReplyParameters: replyTo(o.ReplyToMessageID, o.replyExtras), wireExtras: extras}
		raw, err = c.call(ctx, s, body)
	} else {
		fields := append(c.commonFields(o.mediaOptions()), extras.members()...)
		if o.Emoji != "" {
			fields = append(fields, field{"emoji", o.Emoji})
		}
		raw, err = c.withUploadTimeout().callMultipart(ctx, s, fields,
			[]filePart{{field: "sticker", name: item.name, data: item.data}})
	}
	if err != nil {
		return nil, err
	}
	sent, ok := c.parseSent(raw, "sticker")
	if !ok {
		return nil, withUncertainty(spec{}, invalidResponse(op))
	}
	return sent, nil
}

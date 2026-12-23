package telegram

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

func invokePollsSend(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	var arguments struct {
		Chat string `json:"chat"`
		PollOptions
	}
	if err := decodeStrict(raw, &arguments); err != nil {
		return nil, providerError("send poll", "the validated arguments could not be read")
	}
	if err := arguments.PollOptions.validate(); err != nil {
		return nil, err
	}
	if err := checkPollPlace(resolved, arguments.Chat, arguments.PollOptions); err != nil {
		return nil, err
	}
	client, err := openSend(ctx, resolved, secrets, red, arguments.Chat, &arguments.MessageThreadID,
		arguments.ReplyToMessageID, &arguments.sendExtras, arguments.InlineKeyboard, nil)
	if err != nil {
		return nil, err
	}
	return client.SendPoll(ctx, arguments.PollOptions)
}

// SendPoll performs exactly one sendPoll request without retrying an ambiguous result.
func (c *Client) SendPoll(ctx context.Context, o PollOptions) (map[string]any, error) {
	if c.target == "" {
		return nil, providerError("send poll", "no chat was selected")
	}
	if err := o.validate(); err != nil {
		return nil, err
	}
	type pollOption struct {
		Text string `json:"text"`
	}
	options := make([]pollOption, len(o.Options))
	for i, text := range o.Options {
		options[i] = pollOption{Text: text}
	}
	extras, err := c.wire(ctx, o.sendExtras, o.InlineKeyboard)
	if err != nil {
		return nil, err
	}
	body := struct {
		ChatID                string           `json:"chat_id"`
		MessageThreadID       int64            `json:"message_thread_id,omitempty"`
		Question              string           `json:"question"`
		Options               []pollOption     `json:"options"`
		IsAnonymous           *bool            `json:"is_anonymous,omitempty"`
		Type                  string           `json:"type,omitempty"`
		AllowsMultipleAnswers bool             `json:"allows_multiple_answers,omitempty"`
		CorrectOptionIDs      []int            `json:"correct_option_ids,omitempty"`
		Explanation           string           `json:"explanation,omitempty"`
		OpenPeriod            int64            `json:"open_period,omitempty"`
		CloseDate             int64            `json:"close_date,omitempty"`
		DisableNotification   bool             `json:"disable_notification,omitempty"`
		ProtectContent        bool             `json:"protect_content,omitempty"`
		ReplyParameters       *replyParameters `json:"reply_parameters,omitempty"`
		wireExtras
		pollExtras
	}{
		ChatID: c.target, MessageThreadID: o.MessageThreadID, Question: o.Question, Options: options,
		IsAnonymous: o.IsAnonymous, Type: o.Type, AllowsMultipleAnswers: o.AllowsMultipleAnswers,
		CorrectOptionIDs: o.CorrectOptionIDs, Explanation: o.Explanation, OpenPeriod: o.OpenPeriod,
		CloseDate: o.CloseDate, DisableNotification: o.DisableNotification, ProtectContent: o.ProtectContent,
		ReplyParameters: replyTo(o.ReplyToMessageID, o.replyExtras), wireExtras: extras,
		pollExtras: o.pollExtras,
	}
	raw, err := c.call(ctx, spec{op: "send poll", method: "sendPoll", limit: defaultResponseBytes}, body)
	if err != nil {
		return nil, err
	}
	var message struct {
		MessageID int64 `json:"message_id"`
		Date      int64 `json:"date"`
		Poll      struct {
			ID string `json:"id"`
		} `json:"poll"`
	}
	if json.Unmarshal(raw, &message) != nil || message.MessageID <= 0 || message.Date <= 0 ||
		message.Poll.ID == "" || len(message.Poll.ID) > maxPollIDBytes {
		return nil, withUncertainty(spec{}, invalidResponse("send poll"))
	}
	return map[string]any{"message_id": message.MessageID, "date": message.Date, "poll_id": message.Poll.ID}, nil
}

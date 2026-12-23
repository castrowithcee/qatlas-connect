package telegram

import (
	"context"
	"encoding/json"
)

// commonBody is the shared members of a structured send, those of the shared options included.
func (c *Client) commonBody(ctx context.Context, o SendCommon) (commonBody, error) {
	b := o.body()
	var err error
	b.wireExtras, err = c.wire(ctx, o.sendExtras, nil)
	return b, err
}

// sendStructured performs exactly one request and reads only message_id and date of the sent message.
func (c *Client) sendStructured(ctx context.Context, op, method string, body any) (map[string]any, error) {
	raw, err := c.call(ctx, spec{op: op, method: method, limit: structuredResponseOver}, body)
	if err != nil {
		return nil, err
	}
	var message sentHead
	decoded := json.Unmarshal(raw, &message)
	sent, ok := message.out()
	if decoded != nil || !ok {
		return nil, withUncertainty(spec{}, invalidResponse(op))
	}
	return sent, nil
}

// SendLocation performs exactly one sendLocation request without retrying an ambiguous result.
func (c *Client) SendLocation(ctx context.Context, o LocationOptions) (map[string]any, error) {
	if c.target == "" {
		return nil, providerError("send location", "no chat was selected")
	}
	if err := o.validate(); err != nil {
		return nil, err
	}
	body, err := c.commonBody(ctx, o.SendCommon)
	if err != nil {
		return nil, err
	}
	return c.sendStructured(ctx, "send location", "sendLocation", struct {
		ChatID               string   `json:"chat_id"`
		Latitude             float64  `json:"latitude"`
		Longitude            float64  `json:"longitude"`
		HorizontalAccuracy   *float64 `json:"horizontal_accuracy,omitempty"`
		LivePeriod           *int64   `json:"live_period,omitempty"`
		Heading              *int64   `json:"heading,omitempty"`
		ProximityAlertRadius *int64   `json:"proximity_alert_radius,omitempty"`
		commonBody
	}{c.target, *o.Latitude, *o.Longitude, o.HorizontalAccuracy, o.LivePeriod, o.Heading, o.ProximityAlertRadius,
		body})
}

// SendVenue performs exactly one sendVenue request without retrying an ambiguous result.
func (c *Client) SendVenue(ctx context.Context, o VenueOptions) (map[string]any, error) {
	if c.target == "" {
		return nil, providerError("send venue", "no chat was selected")
	}
	if err := o.validate(); err != nil {
		return nil, err
	}
	body, err := c.commonBody(ctx, o.SendCommon)
	if err != nil {
		return nil, err
	}
	return c.sendStructured(ctx, "send venue", "sendVenue", struct {
		ChatID    string  `json:"chat_id"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Title     string  `json:"title"`
		Address   string  `json:"address"`
		commonBody
	}{c.target, *o.Latitude, *o.Longitude, o.Title, o.Address, body})
}

// SendContact performs exactly one sendContact request without retrying an ambiguous result.
func (c *Client) SendContact(ctx context.Context, o ContactOptions) (map[string]any, error) {
	if c.target == "" {
		return nil, providerError("send contact", "no chat was selected")
	}
	if err := o.validate(); err != nil {
		return nil, err
	}
	body, err := c.commonBody(ctx, o.SendCommon)
	if err != nil {
		return nil, err
	}
	return c.sendStructured(ctx, "send contact", "sendContact", struct {
		ChatID      string `json:"chat_id"`
		PhoneNumber string `json:"phone_number"`
		FirstName   string `json:"first_name"`
		LastName    string `json:"last_name,omitempty"`
		commonBody
	}{c.target, o.PhoneNumber, o.FirstName, o.LastName, body})
}

// SendDice performs exactly one sendDice request without retrying an ambiguous result.
func (c *Client) SendDice(ctx context.Context, o DiceOptions) (map[string]any, error) {
	if c.target == "" {
		return nil, providerError("send dice", "no chat was selected")
	}
	if err := o.validate(); err != nil {
		return nil, err
	}
	body, err := c.commonBody(ctx, o.SendCommon)
	if err != nil {
		return nil, err
	}
	return c.sendStructured(ctx, "send dice", "sendDice", struct {
		ChatID string `json:"chat_id"`
		Emoji  string `json:"emoji,omitempty"`
		commonBody
	}{c.target, o.Emoji, body})
}

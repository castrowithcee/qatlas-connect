package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var stickersetsCreate = capability.Descriptor{
	ID:      Provider + ".sticker-sets.create",
	Version: 1,
	Title:   "Create a Telegram sticker set",
	Description: "Create a sticker set owned by a user, from 1 through 50 uploaded stickers. The name must end in " +
		"_by_ and the bot's username. Needs the bot target. An unclear outcome is never repeated",
	Tags:     []string{"telegram", "stickers", "create"},
	Risk:     stickerSetMutationRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	Provider: Provider,
	Group:    groupStickers,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + userIDSchema + `,` + stickerSetNameSchema + `,` +
		`"title":{"type":"string","minLength":1,"maxLength":64},` +
		`"sticker_type":{"type":"string","enum":["regular","mask","custom_emoji"]},` +
		`"needs_repainting":{"type":"boolean"},` +
		`"stickers":{"type":"array","minItems":1,"maxItems":50,"items":` +
		string(addProperties(json.RawMessage(inputStickerSchema), maskPositionSchema+`,`)) + `}},` +
		`"required":["user_id","name","title","stickers"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"},` +
		`"created":{"type":"boolean"}},"required":["name","created"],"additionalProperties":false}`),
	Arguments: []capability.Argument{
		{Name: "user_id", Required: true, Description: "Telegram user identifier who owns the sticker set"},
		{Name: "name", Required: true, Description: "Sticker set name of letters, digits, and underscores, ending in " +
			"_by_ and the bot's username"},
		{Name: "title", Required: true, Description: "Sticker set title, from 1 through 64 characters"},
		{Name: "sticker_type", Description: "regular (default), mask, or custom_emoji"},
		{Name: "needs_repainting", Description: "custom_emoji sets only: repaint the stickers in the color of their context"},
		{Name: "stickers", Required: true, Description: "From 1 through 50 stickers, each " + inputStickerHelp +
			"; for sticker_type mask also an optional mask_position with point (forehead, eyes, mouth, or chin), " +
			"x_shift and y_shift (-2 through 2) and scale (0.1 through 4)"},
	},
	Fields: []capability.Field{
		{Name: "name", Description: "Name of the created sticker set"},
		{Name: "created", Description: "True when Telegram accepted the sticker set"},
	},
	Examples: []capability.Example{{Description: "Create a sticker set from an uploaded file",
		Arguments: json.RawMessage(`{"user_id":42,"name":"animals_by_mybot","title":"Animals","stickers":` +
			`[{"file_ref":"<file_ref of stickers.upload-file>","format":"static","emoji_list":["🐶"]}]}`)}},
}

// newSetSticker is an InputSticker of a new set, which alone takes a mask position.
type newSetSticker struct {
	inputStickerArg
	MaskPosition *maskPosition `json:"mask_position"`
}

type newSetStickerBody struct {
	inputStickerBody
	MaskPosition *maskPositionBody `json:"mask_position,omitempty"`
}

type newStickerSet struct {
	UserID          int64           `json:"user_id"`
	Name            string          `json:"name"`
	Title           string          `json:"title"`
	StickerType     string          `json:"sticker_type"`
	NeedsRepainting bool            `json:"needs_repainting"`
	Stickers        []newSetSticker `json:"stickers"`
}

func (a newStickerSet) validate(op string) error {
	if err := validUserID(op, a.UserID); err != nil {
		return err
	}
	if !validStickerSetName(a.Name) {
		return providerError(op, "the sticker set name must have from 1 through 64 letters, digits, or underscores")
	}
	if err := checkStickerSetTitle(op, a.Title); err != nil {
		return err
	}
	switch a.StickerType {
	case "", "regular", "mask", "custom_emoji":
	default:
		return providerError(op, "sticker_type must be regular, mask, or custom_emoji")
	}
	if a.NeedsRepainting && a.StickerType != "custom_emoji" {
		return &provider.InvalidRequestError{Message: "needs_repainting needs sticker_type custom_emoji"}
	}
	if len(a.Stickers) < 1 || len(a.Stickers) > maxStickersPerCreate {
		return providerError(op, "from 1 through 50 stickers are required")
	}
	return nil
}

// masks checks the mask positions and returns one per sticker, nil where there is none.
func (a newStickerSet) masks(op string) ([]*maskPositionBody, error) {
	masks := make([]*maskPositionBody, len(a.Stickers))
	for i, s := range a.Stickers {
		if s.MaskPosition != nil && a.StickerType != "mask" {
			return nil, &provider.InvalidRequestError{Message: "mask_position needs sticker_type mask"}
		}
		mask, err := checkMaskPosition(op, s.MaskPosition)
		var refused *provider.Error
		if errors.As(err, &refused) {
			return nil, &provider.InvalidRequestError{Message: refused.Message}
		}
		masks[i] = mask
	}
	return masks, nil
}

func invokeStickersetsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	return invokeStickersetsCreateWith(ctx, resolved, secrets, red, raw, nil)
}

func invokeStickersetsCreateWith(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage, httpClient *http.Client) (any, error) {
	const op = "create sticker set"
	var arguments newStickerSet
	if err := decodeStrict(raw, &arguments); err != nil {
		return nil, providerError(op, "the validated arguments could not be read")
	}
	if err := arguments.validate(op); err != nil {
		return nil, err
	}
	masks, err := arguments.masks(op)
	if err != nil {
		return nil, err
	}
	if resolved == nil {
		return nil, providerError(op, "no connection was selected")
	}
	if err := requireBotScope(resolved); err != nil {
		return nil, err
	}
	refs := make([]parsedRef, len(arguments.Stickers))
	for i, s := range arguments.Stickers {
		if refs[i], err = checkInputSticker(op, resolved, s.inputStickerArg); err != nil {
			return nil, err
		}
	}
	client, err := openWithHTTP(ctx, resolved, secrets, red, httpClient)
	if err != nil {
		return nil, err
	}
	return client.createStickerSet(ctx, op, arguments, refs, masks)
}

// createStickerSet verifies the references and the owner of the set, then performs exactly one request.
func (c *Client) createStickerSet(ctx context.Context, op string, a newStickerSet, refs []parsedRef,
	masks []*maskPositionBody) (map[string]any, error) {
	stickers := make([]newSetStickerBody, len(a.Stickers))
	for i, s := range a.Stickers {
		body, err := c.inputStickerBody(s.inputStickerArg, refs[i])
		if err != nil {
			return nil, err
		}
		stickers[i] = newSetStickerBody{body, masks[i]}
	}
	if err := c.ownStickerSet(ctx, op, a.Name); err != nil {
		return nil, err
	}
	body := struct {
		UserID          int64               `json:"user_id"`
		Name            string              `json:"name"`
		Title           string              `json:"title"`
		StickerType     string              `json:"sticker_type,omitempty"`
		Stickers        []newSetStickerBody `json:"stickers"`
		NeedsRepainting bool                `json:"needs_repainting,omitempty"`
	}{a.UserID, a.Name, a.Title, a.StickerType, stickers, a.NeedsRepainting}
	if err := c.mutateStickerSet(ctx, op, "createNewStickerSet", body); err != nil {
		return nil, err
	}
	return map[string]any{"name": a.Name, "created": true}, nil
}

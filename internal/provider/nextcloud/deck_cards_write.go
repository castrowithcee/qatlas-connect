package nextcloud

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Card changes through the Deck REST API below a bound board. Deck resolves a card by its ID alone and does
// not check the board of the path, so one pre-read of the bound board's stacks must show the card in the
// named stack and, for a creation or move, the target stack; anything else is refused like a missing object.
// An archived card can only be restored: it is read from the archived listing and changed in no other way.

const (
	modeMove = "move"

	maxDeckDueDate = 40

	uncertainDeckCard = "; the change may have been applied, check deck.cards.get or deck.stacks.list before repeating"

	messageDeckCardChanged = "the card changed since it was read, read it again"
)

const (
	deckDescriptionSchema = `{"type":"string","maxLength":8192,"x-form":"text up to 8 KiB, line breaks and tabs allowed"}`
	deckDueSchema         = `{"type":"string","maxLength":40,"x-form":"RFC 3339 time, or an empty string to clear it"}`
	deckCardResultSchema  = `{"type":"object","properties":{"%s":{"type":"boolean"},"card":` + deckCardSchema + `},` +
		`"required":["%s","card"],"additionalProperties":false}`
	deckStartSchema       = `{"type":"string","maxLength":40,"x-form":"RFC 3339 time"}`
	deckCardCreatedSchema = `{"type":"object","properties":{"created":{"type":"boolean"},"card":` + deckCardSchema +
		`,"not_applied":{"type":"array","items":{"type":"string"}}},"required":["created","card"],` +
		`"additionalProperties":false}`
)

var (
	deckStackOfCardArgument = capability.Argument{
		Name: "stack_id", Description: "Numeric ID of the stack that holds the card, as reported by deck.stacks.list", Required: true,
	}
	deckCardIDArgument = capability.Argument{
		Name: "card_id", Description: "Numeric card ID as reported by deck.stacks.list", Required: true,
	}
	deckCardOrderArgument   = capability.Argument{Name: "order", Description: "Position in the stack, 0 to 10000; default last"}
	deckDescriptionArgument = capability.Argument{
		Name: "description", Description: "Card description, up to 8 KiB; control characters other than line breaks and tabs are refused",
	}
	deckDueArgument = capability.Argument{
		Name: "duedate", Description: "Due time as RFC 3339; an empty string clears it",
	}
)

func deckCardResult(flag string) json.RawMessage {
	return json.RawMessage(strings.ReplaceAll(deckCardResultSchema, "%s", flag))
}

var deckCardsCreate = capability.Descriptor{
	ID: Provider + ".deck.cards.create", Version: 1, Title: "Create a Nextcloud Deck card",
	Description: "Create exactly one confirmed card in a stack of a bound Deck board; the identity needs the edit " +
		"right on the board. One read-only pre-check must show the stack in the board, then exactly one request; " +
		"without order the card goes last. Labels and assignments are not set",
	Tags: []string{"nextcloud", "deck", "cards", "create"}, Provider: Provider,
	Risk: deckWriteRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{"board_id":` + deckIDSchema + `,"stack_id":` +
		deckIDSchema + `,"title":` + deckTitleSchema + `,"description":` + deckDescriptionSchema + `,"duedate":` +
		deckDueSchema + `,"startdate":` + deckStartSchema + `,"color":` + deckColorSchema + `,"order":` + deckOrderSchema +
		`},"required":["board_id","stack_id","title"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(deckCardCreatedSchema),
	Arguments: []capability.Argument{deckBoardIDArgument,
		{Name: "stack_id", Description: "Numeric ID of the target stack, as reported by deck.stacks.list", Required: true},
		{Name: "title", Description: "Card title, 1 to 100 characters", Required: true},
		deckDescriptionArgument, deckDueArgument,
		{Name: "startdate", Description: "Start time as RFC 3339; needs Deck 1.18 or later"},
		{Name: "color", Description: "Card color as six hex digits without #; needs Deck 1.18 or later"},
		deckCardOrderArgument},
	Fields: []capability.Field{
		{Name: "created", Description: "True when Deck created the card"},
		{Name: "card", Description: "The new card as Deck reports it, untrusted data"},
		{Name: "not_applied", Description: "Requested startdate or color the answer of Deck does not show; the card " +
			"exists, an older Deck ignores both"},
	},
	Examples: []capability.Example{{Description: "Add a card", Arguments: json.RawMessage(`{"board_id":"7","stack_id":"3","title":"Plan"}`)}},
}

var deckCardsUpdate = capability.Descriptor{
	ID: Provider + ".deck.cards.update", Version: 1, Title: "Change a Nextcloud Deck card",
	Description: "Change the title, description, due time, or archived state of exactly one confirmed card of a bound " +
		"Deck board, at least one field; the identity needs the edit right on the board. last_modified from " +
		"deck.cards.get or deck.stacks.list must match the card as read by the one pre-check, else nothing is sent. " +
		"The card is sent back as read with the change; fields not given keep their value. An archived card can " +
		"only be restored with archived false, which takes no other field",
	Tags: []string{"nextcloud", "deck", "cards", "update", "archive"}, Provider: Provider,
	Risk: deckWriteRisk(capability.EffectUpdate, capability.IdempotencyIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{"board_id":` + deckIDSchema + `,"stack_id":` +
		deckIDSchema + `,"card_id":` + deckIDSchema + `,"last_modified":{"type":"integer","minimum":0},"title":` +
		deckTitleSchema + `,"description":` + deckDescriptionSchema + `,"duedate":` + deckDueSchema +
		`,"archived":{"type":"boolean"}},"required":["board_id","stack_id","card_id","last_modified"],` +
		`"additionalProperties":false}`),
	OutputSchema: deckCardResult("updated"),
	Arguments: []capability.Argument{deckBoardIDArgument, deckStackOfCardArgument, deckCardIDArgument,
		{Name: "last_modified", Description: "last_modified of the card as read; a card changed since is refused", Required: true},
		{Name: "title", Description: "New card title, 1 to 100 characters"},
		{Name: "description", Description: "New description, up to 8 KiB; an empty string clears it"},
		{Name: "duedate", Description: "New due time as RFC 3339; an empty string clears it"},
		{Name: "archived", Description: "True archives the card; false restores an archived card and takes no other field"}},
	Fields: []capability.Field{
		{Name: "updated", Description: "True when Deck applied the change"},
		{Name: "card", Description: "The card as Deck reports it after the change, untrusted data"},
	},
	Examples: []capability.Example{{Description: "Rename a card read earlier",
		Arguments: json.RawMessage(`{"board_id":"7","stack_id":"3","card_id":"21","last_modified":1700000100,"title":"Plan v2"}`)}},
}

var deckCardsMove = capability.Descriptor{
	ID: Provider + ".deck.cards.move", Version: 1, Title: "Move a Nextcloud Deck card",
	Description: "Move exactly one confirmed active card to another stack of the same bound Deck board or to another " +
		"position; the identity needs the edit right on the board. One read-only pre-check must show the card in " +
		"the named stack and the target stack in the board, then exactly one request; without order the card goes " +
		"last. Archived cards are not moved",
	Tags: []string{"nextcloud", "deck", "cards", "move", "reorder"}, Provider: Provider,
	Risk: deckWriteRisk(capability.EffectUpdate, capability.IdempotencyIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{"board_id":` + deckIDSchema + `,"stack_id":` +
		deckIDSchema + `,"card_id":` + deckIDSchema + `,"target_stack_id":` + deckIDSchema + `,"order":` +
		deckOrderSchema + `},"required":["board_id","stack_id","card_id","target_stack_id"],"additionalProperties":false}`),
	OutputSchema: deckCardResult("moved"),
	Arguments: []capability.Argument{deckBoardIDArgument, deckStackOfCardArgument, deckCardIDArgument,
		{Name: "target_stack_id", Description: "Numeric ID of the stack of this board to move the card to", Required: true},
		deckCardOrderArgument},
	Fields: []capability.Field{
		{Name: "moved", Description: "True when Deck moved the card"},
		{Name: "card", Description: "The card as Deck reports it after the move, untrusted data"},
	},
	Examples: []capability.Example{{Description: "Move a card to another stack",
		Arguments: json.RawMessage(`{"board_id":"7","stack_id":"3","card_id":"21","target_stack_id":"4"}`)}},
}

var deckCardsDelete = capability.Descriptor{
	ID: Provider + ".deck.cards.delete", Version: 1, Title: "Delete a Nextcloud Deck card",
	Description: "Delete exactly one confirmed active card of a bound Deck board; the identity needs the edit right " +
		"on the board. Deck deletes softly, but Qatlas Connect offers no restore. One read-only pre-check must show the " +
		"card in the named stack, then exactly one request; archived cards are not deleted",
	Tags: []string{"nextcloud", "deck", "cards", "delete"}, Provider: Provider,
	Risk: deckWriteRisk(capability.EffectDelete, capability.IdempotencyIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{"board_id":` + deckIDSchema + `,"stack_id":` +
		deckIDSchema + `,"card_id":` + deckIDSchema + `},"required":["board_id","stack_id","card_id"],` +
		`"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"deleted":{"type":"boolean"},"card_id":` +
		`{"type":"string"}},"required":["deleted","card_id"],"additionalProperties":false}`),
	Arguments: []capability.Argument{deckBoardIDArgument, deckStackOfCardArgument, deckCardIDArgument},
	Fields: []capability.Field{
		{Name: "deleted", Description: "True when Deck deleted the card"},
		{Name: "card_id", Description: "ID of the deleted card"},
	},
	Examples: []capability.Example{{Description: "Use IDs from deck.stacks.list", Arguments: json.RawMessage(`{"board_id":"7","stack_id":"3","card_id":"21"}`)}},
	// Reachable only through a tools list, never through a profile.
	RequiresToolAllowList: true,
}

// deckCardState is the body of a card change. Deck needs title, type, owner, description, and order on every
// change and drops done when it is missing, so the whole read state goes back with the change.
type deckCardState struct {
	Title       string  `json:"title"`
	Type        string  `json:"type"`
	Owner       string  `json:"owner"`
	Description string  `json:"description"`
	Order       int64   `json:"order"`
	DueDate     *string `json:"duedate"`
	StartDate   *string `json:"startdate"`
	Archived    bool    `json:"archived"`
	Done        *string `json:"done"`
	Color       *string `json:"color,omitempty"`
}

type deckCardCreateState struct {
	Title       string  `json:"title"`
	Type        string  `json:"type"`
	Order       int64   `json:"order"`
	Description string  `json:"description"`
	DueDate     *string `json:"duedate,omitempty"`
	StartDate   *string `json:"startdate,omitempty"`
	Color       *string `json:"color,omitempty"`
}

type deckCardMoveState struct {
	StackID int64 `json:"stackId"`
	Order   int64 `json:"order"`
}

// cardStacks reads the stacks of the bound board once, with the active or the archived cards, and drops
// deleted stacks.
func (c *Client) cardStacks(ctx context.Context, op, boardID string, archived bool) ([]rawStack, error) {
	stacks, err := c.readStacks(ctx, op, boardID, archived)
	if err != nil {
		return nil, err
	}
	live := stacks[:0:0]
	for _, stack := range stacks {
		if stack.DeletedAt == 0 {
			live = append(live, stack)
		}
	}
	return live, nil
}

// cardIn finds the card in the named stack of the read; any other card is refused like a missing one.
func cardIn(op string, stacks []rawStack, stackID, cardID string) (rawCard, error) {
	stack, err := stackIn(op, stacks, stackID)
	if err != nil {
		return rawCard{}, err
	}
	for _, card := range stack.Cards {
		if string(card.ID) == cardID {
			return card, nil
		}
	}
	return rawCard{}, deckNotFound(op)
}

// endOrder is the position after the last card of the stack, ignoring the card that is being moved.
func endOrder(stack rawStack, skipID string) int64 {
	var order int64
	for _, card := range stack.Cards {
		if string(card.ID) != skipID && card.Order >= order {
			order = card.Order + 1
		}
	}
	return min(order, maxDeckStackOrder)
}

// readCardAnswer reads the card a change answered with; stackID is the stack it must be in, empty when any.
func readCardAnswer(op string, raw json.RawMessage, id, stackID string) (DeckCard, error) {
	var card rawCard
	if err := json.Unmarshal(raw, &card); err != nil || card.ID == "" || id != "" && string(card.ID) != id ||
		stackID != "" && string(card.StackID) != stackID {
		return DeckCard{}, withUncertainty(invalidResponse(op, "the Nextcloud card answer could not be read"), uncertainDeckCard)
	}
	return cardOf(card, maxDeckCardText), nil
}

func (c *Client) createDeckCard(ctx context.Context, op string, input deckCardArguments) (any, error) {
	stacks, err := c.cardStacks(ctx, op, input.BoardID, false)
	if err != nil {
		return nil, err
	}
	target, err := stackIn(op, stacks, input.StackID)
	if err != nil {
		return nil, err
	}
	state := deckCardCreateState{Title: *input.Title, Type: "plain", Order: endOrder(target, "")}
	if input.Order != nil {
		state.Order = *input.Order
	}
	if input.Description != nil {
		state.Description = *input.Description
	}
	if input.DueDate != nil && *input.DueDate != "" {
		state.DueDate = input.DueDate
	}
	state.StartDate, state.Color = input.StartDate, input.Color
	raw, err := c.deckSend(ctx, op, uncertainDeckCard, http.MethodPost, state, "boards", input.BoardID, "stacks",
		input.StackID, "cards")
	if err != nil {
		return nil, err
	}
	card, err := readCardAnswer(op, raw, "", input.StackID)
	if err != nil {
		return nil, err
	}
	result := map[string]any{"created": true, "card": card}
	if missing := notAppliedCard(raw, input); len(missing) > 0 {
		result["not_applied"] = missing
	}
	return result, nil
}

// notAppliedCard names the start time and color the new card does not show: Deck before 1.18 ignores both
// on creation without an error.
func notAppliedCard(raw json.RawMessage, input deckCardArguments) []string {
	var card rawCard
	// readCardAnswer has already accepted raw.
	_ = json.Unmarshal(raw, &card)
	var missing []string
	if input.StartDate != nil && !sameDeckTime(card.StartDate, *input.StartDate) {
		missing = append(missing, "startdate")
	}
	if input.Color != nil && (card.Color == nil || !strings.EqualFold(*card.Color, *input.Color)) {
		missing = append(missing, "color")
	}
	return missing
}

func sameDeckTime(got *string, want string) bool {
	if got == nil {
		return false
	}
	a, errGot := time.Parse(time.RFC3339, *got)
	b, errWant := time.Parse(time.RFC3339, want)
	return errGot == nil && errWant == nil && a.Unix() == b.Unix()
}

func (c *Client) updateDeckCard(ctx context.Context, op string, input deckCardArguments) (any, error) {
	restore := input.Archived != nil && !*input.Archived
	stacks, err := c.cardStacks(ctx, op, input.BoardID, restore)
	if err != nil {
		return nil, err
	}
	current, err := cardIn(op, stacks, input.StackID, input.CardID)
	if err != nil {
		return nil, err
	}
	if current.LastModified != *input.LastModified {
		return nil, providerError(op, messageDeckCardChanged)
	}
	if current.Owner.UID == "" {
		return nil, invalidResponse(op, "the owner of the card could not be read")
	}
	state := deckCardState{
		Title: current.Title, Type: current.Type, Owner: current.Owner.UID, Description: current.Description,
		Order: current.Order, DueDate: current.DueDate, StartDate: current.StartDate, Archived: current.Archived,
		Done: current.Done, Color: current.Color,
	}
	if state.Type == "" {
		state.Type = "plain"
	}
	if input.Title != nil {
		state.Title = *input.Title
	}
	if input.Description != nil {
		state.Description = *input.Description
	}
	if input.DueDate != nil {
		state.DueDate = nil
		if *input.DueDate != "" {
			state.DueDate = input.DueDate
		}
	}
	if input.Archived != nil {
		state.Archived = *input.Archived
	}
	raw, err := c.deckSend(ctx, op, uncertainDeckCard, http.MethodPut, state, "boards", input.BoardID, "stacks",
		input.StackID, "cards", input.CardID)
	if err != nil {
		return nil, err
	}
	card, err := readCardAnswer(op, raw, input.CardID, input.StackID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"updated": true, "card": card}, nil
}

func (c *Client) moveDeckCard(ctx context.Context, op string, input deckCardArguments) (any, error) {
	stacks, err := c.cardStacks(ctx, op, input.BoardID, false)
	if err != nil {
		return nil, err
	}
	if _, err := cardIn(op, stacks, input.StackID, input.CardID); err != nil {
		return nil, err
	}
	target, err := stackIn(op, stacks, input.TargetStackID)
	if err != nil {
		return nil, err
	}
	targetID, err := strconv.ParseInt(input.TargetStackID, 10, 64)
	if err != nil {
		return nil, providerError(op, "a Deck ID is a number")
	}
	state := deckCardMoveState{StackID: targetID, Order: endOrder(target, input.CardID)}
	if input.Order != nil {
		state.Order = *input.Order
	}
	raw, err := c.deckSend(ctx, op, uncertainDeckCard, http.MethodPut, state, "boards", input.BoardID, "stacks",
		input.StackID, "cards", input.CardID, "reorder")
	if err != nil {
		return nil, err
	}
	card, err := readMovedCard(op, raw, input.CardID, input.TargetStackID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"moved": true, "card": card}, nil
}

// readMovedCard reads the answer of a reorder, which Deck gives as the cards of the target stack; a single
// card is accepted too. The moved card must be in it, in the target stack.
func readMovedCard(op string, raw json.RawMessage, id, stackID string) (DeckCard, error) {
	var cards []rawCard
	if err := json.Unmarshal(raw, &cards); err != nil {
		return readCardAnswer(op, raw, id, stackID)
	}
	for _, card := range cards {
		if string(card.ID) == id {
			encoded, err := json.Marshal(card)
			if err != nil {
				break
			}
			return readCardAnswer(op, encoded, id, stackID)
		}
	}
	return DeckCard{}, withUncertainty(invalidResponse(op, "the Nextcloud card answer could not be read"), uncertainDeckCard)
}

func (c *Client) deleteDeckCard(ctx context.Context, op string, input deckCardArguments) (any, error) {
	stacks, err := c.cardStacks(ctx, op, input.BoardID, false)
	if err != nil {
		return nil, err
	}
	if _, err := cardIn(op, stacks, input.StackID, input.CardID); err != nil {
		return nil, err
	}
	raw, err := c.deckSend(ctx, op, uncertainDeckCard, http.MethodDelete, nil, "boards", input.BoardID, "stacks",
		input.StackID, "cards", input.CardID)
	if err != nil {
		return nil, err
	}
	if _, err := readCardAnswer(op, raw, input.CardID, ""); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": true, "card_id": input.CardID}, nil
}

func invokeDeckCardsWrite(op, mode string, run func(*Client, context.Context, string, deckCardArguments) (any, error),
) capability.Handler {
	return func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
		red *redact.Redactor, raw json.RawMessage) (any, error) {
		input, err := readDeckCardArguments(op, raw, mode)
		if err != nil {
			return nil, err
		}
		client, err := openDeck(ctx, resolved, secrets, red, input.BoardID)
		if err != nil {
			return nil, err
		}
		return run(client, ctx, op, input)
	}
}

var (
	invokeDeckCardsCreate = invokeDeckCardsWrite("create Deck card", modeCreate, (*Client).createDeckCard)
	invokeDeckCardsUpdate = invokeDeckCardsWrite("update Deck card", modeUpdate, (*Client).updateDeckCard)
	invokeDeckCardsMove   = invokeDeckCardsWrite("move Deck card", modeMove, (*Client).moveDeckCard)
	invokeDeckCardsDelete = invokeDeckCardsWrite("delete Deck card", modeDelete, (*Client).deleteDeckCard)
)

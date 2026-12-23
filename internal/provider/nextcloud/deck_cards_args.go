package nextcloud

import (
	"bytes"
	"encoding/json"
	"slices"
	"time"
	"unicode/utf8"
)

// Decoding and local validation of the card change arguments, all before any credential access.

type deckCardArguments struct {
	BoardID       string  `json:"board_id"`
	StackID       string  `json:"stack_id"`
	CardID        string  `json:"card_id"`
	TargetStackID string  `json:"target_stack_id"`
	LastModified  *int64  `json:"last_modified"`
	Title         *string `json:"title"`
	Description   *string `json:"description"`
	DueDate       *string `json:"duedate"`
	StartDate     *string `json:"startdate"`
	Color         *string `json:"color"`
	Order         *int64  `json:"order"`
	Archived      *bool   `json:"archived"`
}

// cleanDeckDescription accepts valid text up to 8 KiB with line breaks and tabs as the only control characters.
func cleanDeckDescription(op string, raw *string) error {
	if raw == nil {
		return nil
	}
	if len(*raw) > maxTextBytes || !utf8.ValidString(*raw) {
		return providerError(op, "the description must be valid text of at most 8 KiB")
	}
	for _, r := range *raw {
		if (r < 0x20 && r != '\n' && r != '\r' && r != '\t') || r == 0x7f {
			return providerError(op, "the description must not contain control characters other than line breaks and tabs")
		}
	}
	return nil
}

// cleanDeckDue accepts an RFC 3339 time or an empty string, which clears the due time.
func cleanDeckDue(op string, raw *string) error {
	if raw == nil || *raw == "" || validDeckTime(*raw) {
		return nil
	}
	return providerError(op, "the due time must be an RFC 3339 time")
}

func validDeckTime(raw string) bool {
	if len(raw) > maxDeckDueDate {
		return false
	}
	_, err := time.Parse(time.RFC3339, raw)
	return err == nil
}

// readDeckCardArguments decodes strictly and validates every value before any credential access. Each mode
// accepts exactly its own fields.
func readDeckCardArguments(op string, raw json.RawMessage, mode string) (deckCardArguments, error) {
	var input deckCardArguments
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return input, providerError(op, "the validated arguments could not be read")
	}
	if err := checkDeckCardValues(op, mode, &input); err != nil {
		return input, err
	}
	if err := checkDeckCardFields(op, mode, input); err != nil {
		return input, err
	}
	return input, checkDeckCardMode(op, mode, input)
}

// checkDeckCardIDs validates the IDs the mode names.
func checkDeckCardIDs(op, mode string, input deckCardArguments) error {
	ids := []string{input.BoardID, input.StackID}
	if mode != modeCreate {
		ids = append(ids, input.CardID)
	}
	if mode == modeMove {
		ids = append(ids, input.TargetStackID)
	}
	for _, id := range ids {
		if err := checkDeckID(op, id); err != nil {
			return err
		}
	}
	return nil
}

// checkDeckCardValues validates the IDs and every given value, and cleans the title.
func checkDeckCardValues(op, mode string, input *deckCardArguments) error {
	if err := checkDeckCardIDs(op, mode, *input); err != nil {
		return err
	}
	title, err := cleanDeckTitle(op, input.Title)
	if err != nil {
		return err
	}
	input.Title = title
	if err := cleanDeckDescription(op, input.Description); err != nil {
		return err
	}
	if err := cleanDeckDue(op, input.DueDate); err != nil {
		return err
	}
	if input.StartDate != nil && !validDeckTime(*input.StartDate) {
		return invalidChoice("the start time must be an RFC 3339 time")
	}
	if input.Color != nil && !validTagColor(*input.Color) {
		return invalidChoice("the color must be six hex digits without #")
	}
	if input.Order != nil && (*input.Order < 0 || *input.Order > maxDeckStackOrder) {
		return providerError(op, "the order must be a whole number from 0 to 10000")
	}
	if input.LastModified != nil && *input.LastModified < 0 {
		return providerError(op, "last_modified must be a non-negative number")
	}
	return nil
}

// checkDeckCardFields refuses every argument the mode does not accept.
func checkDeckCardFields(op, mode string, input deckCardArguments) error {
	fields := map[string]bool{
		"card_id": input.CardID != "", "target_stack_id": input.TargetStackID != "", "last_modified": input.LastModified != nil,
		"title": input.Title != nil, "description": input.Description != nil, "duedate": input.DueDate != nil,
		"startdate": input.StartDate != nil, "color": input.Color != nil,
		"order": input.Order != nil, "archived": input.Archived != nil,
	}
	allowed := map[string][]string{
		modeCreate: {"title", "description", "duedate", "startdate", "color", "order"},
		modeUpdate: {"card_id", "last_modified", "title", "description", "duedate", "archived"},
		modeMove:   {"card_id", "target_stack_id", "order"},
		modeDelete: {"card_id"},
	}[mode]
	for name, given := range fields {
		if given && !slices.Contains(allowed, name) {
			return providerError(op, "the argument "+name+" is not accepted by this tool")
		}
	}
	return nil
}

// checkDeckCardMode refuses a creation or change that lacks what it needs.
func checkDeckCardMode(op, mode string, input deckCardArguments) error {
	switch mode {
	case modeCreate:
		if input.Title == nil {
			return providerError(op, "a title is required")
		}
	case modeUpdate:
		if input.LastModified == nil {
			return providerError(op, "last_modified is required")
		}
		if input.Title == nil && input.Description == nil && input.DueDate == nil && input.Archived == nil {
			return providerError(op, "at least one field to change is required")
		}
		if input.Archived != nil && !*input.Archived && (input.Title != nil || input.Description != nil || input.DueDate != nil) {
			return providerError(op, "restoring an archived card takes no other field")
		}
	}
	return nil
}

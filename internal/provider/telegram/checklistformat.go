package telegram

import (
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

const checklistParseModeSchema = `"parse_mode":{"type":"string","enum":["HTML","MarkdownV2"]},`

// checkParseModes checks the parse_mode of the title and of every task without any credential.
func (l checklistInput) checkParseModes() error {
	if validParseMode(l.ParseMode) && !slices.ContainsFunc(l.Tasks, func(t checklistTask) bool {
		return !validParseMode(t.ParseMode)
	}) {
		return nil
	}
	return &provider.InvalidRequestError{Message: "a checklist parse_mode must be HTML or MarkdownV2"}
}

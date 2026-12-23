package dav

import (
	"github.com/emersion/go-vcard"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// ContactExtras are the optional members of a contact that only a create tool offers. A provider offers them
// by adding ContactCreateExtraSchemas and ContactCreateExtraArguments to its descriptor.
type ContactExtras struct {
	Nicknames  []string `json:"nicknames"`
	Categories []string `json:"categories"`
}

// ContactCreateExtraSchemas are the input schema members of ContactExtras.
const ContactCreateExtraSchemas = `"nicknames":` + listItemSchema + `256` + listSchemaClose + `,` +
	`"categories":` + listItemSchema + `64` + listSchemaClose

// ContactCreateExtraArguments describes ContactExtras for the capability descriptors.
var ContactCreateExtraArguments = []capability.Argument{
	{Name: "nicknames", Description: "At most 20 nicknames of 256 bytes"},
	{Name: "categories", Description: "At most 20 categories of 64 bytes"},
}

// addContactExtras validates the extras and adds one property per entry: the vCard encoder escapes every
// comma, so a joined list would become one value.
func addContactExtras(card vcard.Card, extras ContactExtras) error {
	nicknames, ok := textList(extras.Nicknames, maxContactNickname)
	if !ok {
		return &provider.InvalidRequestError{Message: "a contact takes at most 20 nicknames of 1 to 256 bytes without control characters"}
	}
	categories, ok := textList(extras.Categories, maxContactCategory)
	if !ok {
		return &provider.InvalidRequestError{Message: "a contact takes at most 20 categories of 1 to 64 bytes without control characters"}
	}
	for _, name := range nicknames {
		card.Add(vcard.FieldNickname, &vcard.Field{Value: name})
	}
	for _, name := range categories {
		card.Add(vcard.FieldCategories, &vcard.Field{Value: name})
	}
	return nil
}

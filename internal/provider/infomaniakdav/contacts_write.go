package infomaniakdav

import (
	"encoding/json"
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

const (
	typeEnum         = `"type":{"type":"string","enum":["home","work","cell","voice","fax","other"]}`
	writeTypedSchema = `{"type":"object","properties":{"value":{"type":"string","minLength":1,"maxLength":256},` +
		typeEnum + `},"required":["value"],"additionalProperties":false}`
	writeNameSchema = `{"type":"object","properties":{"family":{"type":"string","maxLength":256},` +
		`"given":{"type":"string","maxLength":256},"additional":{"type":"string","maxLength":256},` +
		`"prefix":{"type":"string","maxLength":256},"suffix":{"type":"string","maxLength":256}},` +
		`"additionalProperties":false}`
	writePostalSchema = `{"type":"object","properties":{` + typeEnum + `,"po_box":{"type":"string","maxLength":256},` +
		`"extended":{"type":"string","maxLength":256},"street":{"type":"string","maxLength":256},` +
		`"locality":{"type":"string","maxLength":256},"region":{"type":"string","maxLength":256},` +
		`"postal_code":{"type":"string","maxLength":256},"country":{"type":"string","maxLength":256}},` +
		`"additionalProperties":false}`
	contactFieldSchemas = `"name":{"type":"string","minLength":1,"maxLength":256},"structured_name":` + writeNameSchema + `,` +
		`"emails":{"type":"array","maxItems":20,"items":` + writeTypedSchema + `},` +
		`"phones":{"type":"array","maxItems":20,"items":` + writeTypedSchema + `},` +
		`"addresses":{"type":"array","maxItems":20,"items":` + writePostalSchema + `},` +
		`"organization":{"type":"string","maxLength":256},"title":{"type":"string","maxLength":256},` +
		`"birthday":{"type":"string","minLength":10,"maxLength":10},"note":{"type":"string","maxLength":4096},` +
		`"urls":{"type":"array","maxItems":20,"items":{"type":"string","minLength":1,"maxLength":256}}`
	addressbookWriteOut = `"addressbook":{"type":"string"},"id":{"type":"string"}`
)

func contactWriteRisk(effect capability.Effect, idempotency capability.Idempotency) capability.Risk {
	return capability.Risk{Effect: effect, Idempotency: idempotency,
		Confirmation: capability.ConfirmationRequired, OpenWorld: true, DataSensitivity: contactsSensitivity}
}

var contactFieldArguments = []capability.Argument{
	{Name: "name", Description: "Formatted name (FN)", Required: true},
	{Name: "structured_name", Description: "Name parts {family, given, additional, prefix, suffix}; no semicolons"},
	{Name: "emails", Description: "At most 20 {value, type} with a plain e-mail address; type is home, work, cell, voice, fax, or other"},
	{Name: "phones", Description: "At most 20 {value, type}; digits with + ( ) . / - and spaces, at most 32 bytes"},
	{Name: "addresses", Description: "At most 20 postal addresses {type, po_box, extended, street, locality, region, postal_code, country}"},
	{Name: "organization", Description: "Organization; no semicolons"},
	{Name: "title", Description: "Job title"},
	{Name: "birthday", Description: "Birthday as a date YYYY-MM-DD"},
	{Name: "note", Description: "Note of at most 4096 bytes; line breaks are kept"},
	{Name: "urls", Description: "At most 20 http or https URLs without credentials; never followed"},
}

var addressbookArgument = capability.Argument{Name: "addressbook", Required: true,
	Description: "ID of an allow-listed address book, the ID of its addressbook/ID target"}

var contactETagArgument = capability.Argument{Name: "etag", Required: true,
	Description: "Entity tag of the contact version to change, as contacts.get or contacts.list reports it"}

var contactIDArgument = capability.Argument{Name: "id", Required: true,
	Description: "Contact id as the list tool reports it: one path segment of the contact resource"}

var contactsCreate = capability.Descriptor{
	ID: Provider + ".contacts.create", Version: 1, Title: "Create an Infomaniak contact",
	Description: "Create one new contact in an allow-listed address book from structured fields. Qatlas Connect builds " +
		"the vCard 3.0 itself and generates the UID and the resource id; nothing raw comes from an argument. One " +
		"PUT with If-None-Match: * stores it, so no existing contact can be replaced. The request is never " +
		"repeated after an unclear result",
	Tags: []string{"infomaniak", "dav", "contacts", "contact", "create"}, Provider: Provider,
	Risk: contactWriteRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + addressbookArgSchema + `,` + contactFieldSchemas + `,` +
		dav.ContactCreateExtraSchemas + `},"required":["addressbook","name"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + addressbookWriteOut + `,"uid":{"type":"string"},` +
		`"etag":{"type":"string"},"created":{"type":"boolean"}},"required":["addressbook","id","uid","created"],` +
		`"additionalProperties":false}`),
	Arguments: append(append([]capability.Argument{addressbookArgument}, contactFieldArguments...),
		dav.ContactCreateExtraArguments...),
	Fields: []capability.Field{
		{Name: "id", Description: "Generated resource id, the id argument of the other contact tools"},
		{Name: "uid", Description: "Generated vCard UID"},
		{Name: "etag", Description: "Entity tag of the new contact when Infomaniak reports one"},
		{Name: "created", Description: "True when Infomaniak accepted the contact"},
	},
	Examples: []capability.Example{{Description: "Create a contact with one e-mail address",
		Arguments: json.RawMessage(`{"addressbook":"main","name":"Ada Example","emails":[{"value":"ada@example.org","type":"work"}]}`)},
		{Description: "Create a contact with a nickname and a category",
			Arguments: json.RawMessage(`{"addressbook":"main","name":"Ada Example","nicknames":["Ada"],"categories":["Friends"]}`)}},
}

var contactsUpdate = capability.Descriptor{
	ID: Provider + ".contacts.update", Version: 1, Title: "Replace an Infomaniak contact",
	Description: "Change one contact of an allow-listed address book by structured fields, bound to its etag. " +
		"Every optional argument the call omits keeps the stored value; an empty value removes it. " +
		"The UID is kept, which needs one GET before the single PUT with If-Match. A contact that holds a photo, a " +
		"group card, or any other property Qatlas Connect does not model is refused and left unchanged. A changed " +
		"etag or a failed precondition changes nothing. The request is never repeated after an unclear result",
	Tags: []string{"infomaniak", "dav", "contacts", "contact", "update"}, Provider: Provider,
	Risk: contactWriteRisk(capability.EffectUpdate, capability.IdempotencyIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + addressbookArgSchema + `,` + idArgSchema + `,` +
		etagArgSchema + `,` + dav.UpdateSchema(contactFieldSchemas+`,`+dav.ContactCreateExtraSchemas) +
		`},"required":["addressbook","id","etag","name"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + addressbookWriteOut + `,"uid":{"type":"string"},` +
		`"etag":{"type":"string"},"updated":{"type":"boolean"}},"required":["addressbook","id","uid","updated"],` +
		`"additionalProperties":false}`),
	Arguments: slices.Concat([]capability.Argument{addressbookArgument, contactIDArgument, contactETagArgument},
		dav.UpdateArguments(slices.Concat(contactFieldArguments, dav.ContactCreateExtraArguments))),
	Fields: []capability.Field{
		{Name: "id", Description: "Contact id"},
		{Name: "uid", Description: "vCard UID of the contact, kept"},
		{Name: "etag", Description: "Entity tag of the new version when Infomaniak reports one"},
		{Name: "updated", Description: "True when Infomaniak accepted the contact"},
	},
	Examples: []capability.Example{{Description: "Rename a contact",
		Arguments: json.RawMessage(`{"addressbook":"main","id":"ada.vcf","etag":"e1","name":"Ada Example"}`)}},
}

var contactsDelete = capability.Descriptor{
	ID: Provider + ".contacts.delete", Version: 1, Title: "Delete an Infomaniak contact",
	Description: "Delete one contact of an allow-listed address book for good, bound to its etag, with one " +
		"DELETE with If-Match. A changed etag deletes nothing. The request is never repeated after an unclear result",
	Tags: []string{"infomaniak", "dav", "contacts", "contact", "delete", "permanent"}, Provider: Provider,
	RequiresToolAllowList: true,
	Risk:                  contactWriteRisk(capability.EffectDelete, capability.IdempotencyIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + addressbookArgSchema + `,` + idArgSchema + `,` +
		etagArgSchema + `},"required":["addressbook","id","etag"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + addressbookWriteOut + `,"deleted":{"type":"boolean"}},` +
		`"required":["addressbook","id","deleted"],"additionalProperties":false}`),
	Arguments: []capability.Argument{addressbookArgument, contactIDArgument, contactETagArgument},
	Fields: []capability.Field{
		{Name: "id", Description: "Contact id"},
		{Name: "deleted", Description: "True when Infomaniak accepted the deletion"},
	},
	Examples: []capability.Example{{Description: "Delete a contact",
		Arguments: json.RawMessage(`{"addressbook":"main","id":"ada.vcf","etag":"e1"}`)}},
}

// ContactWriteResult is the result of the contact create, update, and delete tools.
type ContactWriteResult = dav.ContactWriteResult

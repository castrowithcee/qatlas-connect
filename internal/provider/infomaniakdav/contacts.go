package infomaniakdav

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

const (
	typedValueSchema = `{"type":"object","properties":{"value":{"type":"string"},"type":{"type":"string"},` +
		`"pref":{"type":"integer","minimum":1,"maximum":100}},"additionalProperties":false}`
	nameSchema = `{"type":"object","properties":{"family":{"type":"string"},"given":{"type":"string"},` +
		`"additional":{"type":"string"},"prefix":{"type":"string"},"suffix":{"type":"string"}},` +
		`"additionalProperties":false}`
	postalSchema = `{"type":"object","properties":{"type":{"type":"string"},"po_box":{"type":"string"},` +
		`"extended":{"type":"string"},"street":{"type":"string"},"locality":{"type":"string"},` +
		`"region":{"type":"string"},"postal_code":{"type":"string"},"country":{"type":"string"},` +
		`"pref":{"type":"integer","minimum":1,"maximum":100}},"additionalProperties":false}`
	contactSchema = `{"type":"object","properties":{` +
		`"id":{"type":"string"},"uid":{"type":"string"},"name":{"type":"string"},"structured_name":` + nameSchema + `,` +
		`"email":{"type":"string"},"emails":{"type":"array","items":` + typedValueSchema + `},` +
		`"phones":{"type":"array","items":` + typedValueSchema + `},` +
		`"addresses":{"type":"array","items":` + postalSchema + `},` +
		`"organization":{"type":"string"},"title":{"type":"string"},"birthday":{"type":"string"},` +
		`"note":{"type":"string"},"urls":{"type":"array","items":{"type":"string"}},` +
		`"truncated":{"type":"array","items":{"type":"string"}},"etag":{"type":"string"},` +
		dav.ContactFullProperties + `},"required":["id"],"additionalProperties":false}`
	addressbookArgSchema = `"addressbook":{"type":"string","minLength":1,"maxLength":128}`
)

var contactRisk = capability.Risk{
	Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
	Confirmation: capability.ConfirmationNone, OpenWorld: true, DataSensitivity: contactsSensitivity,
}

var contactFields = append([]capability.Field{
	{Name: "id", Description: "Last path segment of the contact resource, the id argument of the get tool"},
	{Name: "uid", Description: "vCard UID, untrusted data"},
	{Name: "name", Description: "Formatted name (FN), untrusted personal data; built from the structured name if absent"},
	{Name: "email", Description: "First e-mail address, untrusted personal data"},
	{Name: "organization", Description: "Organization, untrusted data"},
	{Name: "structured_name", Description: "Family, given, additional name, prefix, suffix"},
	{Name: "emails", Description: "At most 20 e-mail addresses with type and the PREF parameter as pref"},
	{Name: "phones", Description: "At most 20 phone numbers with type and the PREF parameter as pref"},
	{Name: "addresses", Description: "At most 20 postal addresses with type and the PREF parameter as pref"},
	{Name: "title", Description: "Job title"},
	{Name: "birthday", Description: "Birthday as the card states it"},
	{Name: "note", Description: "Note, untrusted data"},
	{Name: "urls", Description: "At most 20 URLs, untrusted data, never followed"},
	{Name: "truncated", Description: "Names of the members that were cut at their cap"},
	{Name: "etag", Description: "Entity tag of the current version of the contact"},
	{Name: "count", Description: "Number of reported contacts"},
}, dav.ContactFullFields...)

var contactsList = capability.Descriptor{
	ID: Provider + ".contacts.list", Version: 1, Title: "List Infomaniak contacts",
	Description: "List the contacts of one allow-listed address book, ordered by name; the result is limited " +
		"and reports the same members as the get tool, and a card that is not a valid vCard is left out",
	Tags: []string{"infomaniak", "dav", "contacts", "contact", "list"}, Risk: contactRisk, Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + addressbookArgSchema + `,` +
		`"limit":{"type":"integer","minimum":1,"maximum":200},` + dav.ContactFilterSchema() + `},` +
		`"required":["addressbook"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"addressbook":{"type":"string"},` +
		`"contacts":{"type":"array","items":` + contactSchema + `},"count":{"type":"integer"},` +
		`"truncated":{"type":"boolean"}},"required":["addressbook","contacts","count"],` +
		`"additionalProperties":false}`),
	Arguments: []capability.Argument{
		{Name: "addressbook", Description: "ID of an allow-listed address book, the ID of its addressbook/ID target", Required: true},
		{Name: "limit", Description: "Maximum number of contacts, 50 by default and at most 200"},
		{Name: "property_filters", Description: "At most 8 conditions on contact properties; each names a property and " +
			"exactly one of text (1 to 256 bytes, optionally match_type, negate, and collation) or defined false, and " +
			"optionally a parameter with the same condition form"},
		{Name: "test", Description: "anyof (default) or allof: whether any or all of the property_filters must match"},
	},
	Fields: contactFields,
	Examples: []capability.Example{{
		Description: "List the contacts of one address book",
		Arguments:   json.RawMessage(`{"addressbook":"main"}`),
	}},
}

var contactsGet = capability.Descriptor{
	ID: Provider + ".contacts.get", Version: 1, Title: "Read an Infomaniak contact",
	Description: "Read one contact of an allow-listed address book with its structured fields and entity tag; " +
		"embedded binary data and embedded keys are never returned",
	Tags: []string{"infomaniak", "dav", "contacts", "contact", "get"}, Risk: contactRisk, Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + addressbookArgSchema + `,` +
		`"id":{"type":"string","minLength":1,"maxLength":128}},"required":["addressbook","id"],` +
		`"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"addressbook":{"type":"string"},` +
		`"contact":` + contactSchema + `},"required":["addressbook","contact"],"additionalProperties":false}`),
	Arguments: []capability.Argument{
		{Name: "addressbook", Description: "ID of an allow-listed address book, the ID of its addressbook/ID target", Required: true},
		{Name: "id", Description: "Contact id as the list tool reports it: one path segment of the contact resource", Required: true},
	},
	Fields: contactFields,
	Examples: []capability.Example{{
		Description: "Read one contact the list tool reported",
		Arguments:   json.RawMessage(`{"addressbook":"main","id":"ada.vcf"}`),
	}},
}

// Results of the contact read tools.
type (
	ContactsPage  = dav.ContactsPage
	ContactResult = dav.ContactResult
)

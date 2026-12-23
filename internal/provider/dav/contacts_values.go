package dav

import (
	"strings"

	"github.com/emersion/go-vcard"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// setContactName validates the structured name and sets it; an omitted one is empty.
func setContactName(op string, card vcard.Card, name *ContactName) error {
	var ok bool
	structured := ContactName{}
	if name != nil {
		structured = *name
	}
	parts := []*string{&structured.Family, &structured.Given, &structured.Additional, &structured.Prefix, &structured.Suffix}
	for _, part := range parts {
		if *part, ok = component(*part, true); !ok {
			return provider.Fail(op, "structured_name parts must be at most 256 bytes without control characters or semicolons")
		}
	}
	card.SetName(&vcard.Name{FamilyName: structured.Family, GivenName: structured.Given,
		AdditionalName: structured.Additional, HonorificPrefix: structured.Prefix, HonorificSuffix: structured.Suffix})
	return nil
}

// addContactValues validates the lists of e-mail addresses, phone numbers, addresses, and URLs and adds them.
func addContactValues(op string, card vcard.Card, input ContactInput) error {
	if len(input.Emails) > MaxContactEntries || len(input.Phones) > MaxContactEntries ||
		len(input.Addresses) > MaxContactEntries || len(input.URLs) > MaxContactEntries {
		return provider.Fail(op, "a contact takes at most 20 e-mail addresses, phone numbers, addresses, and URLs each")
	}
	for _, entry := range input.Emails {
		params, typed := typeParams(entry.Type)
		if !typed || !ValidAddress(entry.Value) {
			return provider.Fail(op, "each e-mail needs a plain e-mail address and a type from home, work, cell, voice, fax, other")
		}
		card.Add(vcard.FieldEmail, &vcard.Field{Value: entry.Value, Params: params})
	}
	for _, entry := range input.Phones {
		params, typed := typeParams(entry.Type)
		digit := strings.ContainsAny(entry.Value, "0123456789")
		if !typed || !digit || len(entry.Value) > maxPhoneLen || !phonePattern.MatchString(entry.Value) {
			return provider.Fail(op, "each phone needs digits with + ( ) . / - and spaces, at most 32 bytes, and a type from home, work, cell, voice, fax, other")
		}
		card.Add(vcard.FieldTelephone, &vcard.Field{Value: entry.Value, Params: params})
	}
	for _, entry := range input.URLs {
		if !validURL(entry) {
			return provider.Fail(op, "each URL must be an http or https URL without credentials, at most 256 bytes")
		}
		card.Add(vcard.FieldURL, &vcard.Field{Value: entry})
	}
	return addContactAddresses(op, card, input.Addresses)
}

func addContactAddresses(op string, card vcard.Card, addresses []PostalAddress) error {
	var ok bool
	for _, entry := range addresses {
		params, typed := typeParams(entry.Type)
		fields := []*string{&entry.POBox, &entry.Extended, &entry.Street, &entry.Locality, &entry.Region,
			&entry.PostalCode, &entry.Country}
		empty := true
		for _, field := range fields {
			if *field, ok = component(*field, true); !ok {
				typed = false
			}
			empty = empty && *field == ""
		}
		if !typed || empty {
			return provider.Fail(op, "each address needs a type from home, work, cell, voice, fax, other and at least one part of at most 256 bytes without control characters or semicolons")
		}
		address := vcard.Address{PostOfficeBox: entry.POBox, ExtendedAddress: entry.Extended, StreetAddress: entry.Street,
			Locality: entry.Locality, Region: entry.Region, PostalCode: entry.PostalCode, Country: entry.Country}
		card.AddAddress(&address)
		card[vcard.FieldAddress][len(card[vcard.FieldAddress])-1].Params = params
	}
	return nil
}

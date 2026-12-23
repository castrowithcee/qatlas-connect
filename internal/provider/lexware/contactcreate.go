package lexware

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// xRechnungSchema always asks for the vendor number: Lexware wants it whenever a buyer reference is set.
var xRechnungSchema = `{"type":"object","properties":{"buyer_reference":` + textSchema(1, maxName) +
	`,"vendor_number_at_customer":` + textSchema(1, maxName) +
	`},"required":["vendor_number_at_customer"],"additionalProperties":false}`

var xRechnungArgument = capability.Argument{Name: "x_rechnung", Description: "XRechnung data of a public authority: " +
	"object with vendor_number_at_customer (your vendor number there, required) and buyer_reference (Leitweg-ID); " +
	"an XRechnung invoice needs both"}

// contactCreation adds what only a new contact can set; an update refuses these members as unknown.
type contactCreation struct {
	contactChanges
	XRechnung *ContactXRechnung `json:"x_rechnung"`
}

func (c contactCreation) validate() error {
	if x := c.XRechnung; x != nil {
		if x.VendorNumberAtCustomer == "" || utf8.RuneCountInString(x.VendorNumberAtCustomer) > maxName ||
			utf8.RuneCountInString(x.BuyerReference) > maxName {
			return errors.New("x_rechnung needs vendor_number_at_customer and takes buyer_reference, each of 1 to " +
				itoa(maxName) + " characters")
		}
	}
	return c.validateCreate()
}

func invokeContactsCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "create contact"
	var input contactCreation
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil {
		return nil, providerError(op, "the validated arguments could not be read")
	}
	if err := input.validate(); err != nil {
		return nil, providerError(op, err.Error())
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, err
	}
	return client.CreateContact(ctx, input)
}

// CreateContact posts one contact at version 0: exactly one request, never repeated.
func (c *Client) CreateContact(ctx context.Context, input contactCreation) (*createResult, error) {
	const op = "create contact"
	object := rawObject{}
	if err := object.set("version", 0); err != nil {
		return nil, providerError(op, "the change could not be applied")
	}
	if err := input.set(op, false, object); err != nil {
		return nil, err
	}
	if x := input.XRechnung; x != nil {
		wire := map[string]string{"vendorNumberAtCustomer": x.VendorNumberAtCustomer}
		if x.BuyerReference != "" {
			wire["buyerReference"] = x.BuyerReference
		}
		if err := object.set("xRechnung", wire); err != nil {
			return nil, providerError(op, "the change could not be applied")
		}
	}
	return c.postObject(ctx, op, "/v1/contacts", object, contactMayExist, "a contact")
}

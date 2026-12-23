package lexware

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// The position schemas of the drafts. Only quotations know optional positions and alternatives: Lexware
// takes an alternative solely as a sub item, which is neither optional nor nests further.
const (
	lineItemMembers = `"type":{"type":"string","enum":["custom","text","service","material"]},"id":{"type":"string","maxLength":36},"name":{"type":"string","minLength":1,"maxLength":255},"description":{"type":"string","maxLength":4096},"quantity":{"type":"number"},"unit_name":{"type":"string","maxLength":64},"currency":{"type":"string","minLength":3,"maxLength":3},"net_amount":{"type":"number"},"gross_amount":{"type":"number"},"tax_rate_percentage":{"type":"number"},"discount_percentage":{"type":"number"}`
	lineItemsHead   = `"line_items":{"type":"array","minItems":1,"maxItems":100,"items":{"type":"object","properties":{` + lineItemMembers
	lineItemsTail   = `},"required":["type","name"],"additionalProperties":false}}`
	plainLineItems  = lineItemsHead + lineItemsTail

	quotationLineItems = lineItemsHead + `,"optional":{"type":"boolean"},"sub_items":{"type":"array","minItems":1,` +
		`"maxItems":100,"items":{"type":"object","properties":{` + lineItemMembers + `,"alternative":{"type":"boolean"}},` +
		`"required":["type","name","alternative"],"additionalProperties":false}}` + lineItemsTail
)

var alternativesExample = capability.Example{
	Description: "One position with an alternative and one optional position",
	Arguments: json.RawMessage(`{"voucher_date":"2026-09-12T00:00:00+02:00","expiration_date":"2026-10-12T00:00:00+02:00",` +
		`"address":{"contact_id":"11111111-2222-3333-4444-555555555555"},` +
		`"line_items":[{"type":"custom","name":"Oak table","quantity":1,"unit_name":"piece","net_amount":900,` +
		`"tax_rate_percentage":19,"sub_items":[{"type":"custom","name":"Pine table","quantity":1,"unit_name":"piece",` +
		`"net_amount":600,"tax_rate_percentage":19,"alternative":true}]},` +
		`{"type":"custom","name":"Delivery","quantity":1,"unit_name":"piece","net_amount":50,` +
		`"tax_rate_percentage":19,"optional":true}],` +
		`"currency":"EUR","tax_type":"net","shipping_type":"none"}`),
}

func withAlternatives(schema string) string {
	return strings.Replace(schema, plainLineItems, quotationLineItems, 1)
}

func alternativeArguments(arguments []capability.Argument) []capability.Argument {
	out := slices.Clone(arguments)
	for i := range out {
		if out[i].Name == "line_items" {
			out[i].Description += "; a position may set optional, and offers alternatives to itself in sub_items: " +
				"1 to 100 positions of the same form, each with alternative true and without optional or sub_items. " +
				"Lexware refuses to follow up a quotation with optional or alternative positions"
		}
	}
	return out
}

// checkSubItems refuses a sub item Lexware would reject. The closed schema already keeps sub items to
// quotations and keeps optional and further sub items out of them.
func (input createInput) checkSubItems() error {
	for _, item := range input.LineItems {
		for _, sub := range item.SubItems {
			if sub.Alternative == nil || !*sub.Alternative {
				return errors.New("every sub item needs alternative true")
			}
			if err := sub.validate(input.TaxType, input.Currency, false); err != nil {
				return err
			}
		}
	}
	return nil
}

// validate checks one position or sub item.
func (item draftLineItem) validate(taxType, currency string, mayOmit bool) error {
	if item.Type != "text" && (item.Quantity == "" || item.UnitName == "") {
		return errors.New("a custom, service, or material line item needs quantity and unit_name")
	}
	if err := item.validatePrice(taxType, currency, mayOmit); err != nil {
		return err
	}
	article := item.Type == "service" || item.Type == "material"
	if article && !validUUID(item.ID) {
		return errors.New("a service or material line item needs an id that is a UUID")
	}
	if !article && item.ID != "" {
		return errors.New("only a service or material line item takes an id")
	}
	return nil
}

// payload is the request form of a position.
func (item draftLineItem) payload(currency, taxType string) map[string]any {
	value := map[string]any{"type": item.Type, "name": item.Name}
	if item.ID != "" {
		value["id"] = item.ID
	}
	if item.Description != "" {
		value["description"] = item.Description
	}
	if item.Type != "text" {
		value["quantity"] = item.Quantity
		value["unitName"] = item.UnitName
	}
	if price := item.unitPrice(currency, taxType); price != nil {
		value["unitPrice"] = price
		if item.Discount != "" {
			value["discountPercentage"] = item.Discount
		}
	}
	if item.Optional != nil {
		value["optional"] = *item.Optional
	}
	if item.Alternative != nil {
		value["alternative"] = *item.Alternative
	}
	if len(item.SubItems) > 0 {
		subItems := make([]map[string]any, 0, len(item.SubItems))
		for _, sub := range item.SubItems {
			subItems = append(subItems, sub.payload(currency, taxType))
		}
		value["subItems"] = subItems
	}
	return value
}

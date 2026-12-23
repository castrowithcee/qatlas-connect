package lexware

import (
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// draftLineItem is one position of a sales voucher draft.
type draftLineItem struct {
	Type        string      `json:"type"`
	ID          string      `json:"id,omitempty"`
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Quantity    json.Number `json:"quantity,omitempty"`
	UnitName    string      `json:"unit_name,omitempty"`
	Currency    string      `json:"currency,omitempty"`
	NetAmount   json.Number `json:"net_amount,omitempty"`
	GrossAmount json.Number `json:"gross_amount,omitempty"`
	TaxRate     json.Number `json:"tax_rate_percentage,omitempty"`
	Discount    json.Number `json:"discount_percentage,omitempty"`
	// Quotations only: Optional and SubItems belong to a position, Alternative to a sub item.
	Optional    *bool           `json:"optional,omitempty"`
	Alternative *bool           `json:"alternative,omitempty"`
	SubItems    []draftLineItem `json:"sub_items,omitempty"`
}

// amount is the unit price Lexware reads for the tax type: the gross one for gross, the net one otherwise.
func (item draftLineItem) amount(taxType string) json.Number {
	if taxType == "gross" {
		return item.GrossAmount
	}
	return item.NetAmount
}

func (item draftLineItem) validatePrice(taxType, currency string, mayOmit bool) error {
	if item.Type == "text" {
		return nil
	}
	name, other := "net_amount", item.GrossAmount
	if taxType == "gross" {
		name, other = "gross_amount", item.NetAmount
	}
	if other != "" {
		return errors.New("tax_type " + taxType + " takes " + name + " as the unit price, not the other amount")
	}
	amount := item.amount(taxType)
	priced := amount != "" || item.TaxRate != ""
	if (amount == "" || item.TaxRate == "") && (priced || !mayOmit) {
		return errors.New("a priced line item needs " + name + " and tax_rate_percentage")
	}
	if priced && currency == "" && item.Currency == "" {
		return errors.New("a priced line item needs a currency")
	}
	return nil
}

// unitPrice is nil for a position without a price.
func (item draftLineItem) unitPrice(currency, taxType string) map[string]any {
	amount := item.amount(taxType)
	if item.Type == "text" || amount == "" {
		return nil
	}
	if item.Currency != "" {
		currency = item.Currency
	}
	key := "netAmount"
	if taxType == "gross" {
		key = "grossAmount"
	}
	return map[string]any{"currency": currency, key: amount, "taxRatePercentage": item.TaxRate}
}

var invoiceExamples = []capability.Example{{
	Description: "One service position for an existing contact, delivered on one day",
	Arguments: json.RawMessage(`{"voucher_date":"2026-09-12T00:00:00+02:00",` +
		`"address":{"contact_id":"11111111-2222-3333-4444-555555555555"},` +
		`"line_items":[{"type":"custom","name":"Consulting","quantity":2,"unit_name":"hour",` +
		`"net_amount":120,"tax_rate_percentage":19}],` +
		`"currency":"EUR","tax_type":"net","shipping_type":"service",` +
		`"shipping_date":"2026-09-12T00:00:00+02:00"}`),
}, {
	Description: "The same position with a gross price: tax_type gross takes gross_amount",
	Arguments: json.RawMessage(`{"voucher_date":"2026-09-12T00:00:00+02:00",` +
		`"address":{"contact_id":"11111111-2222-3333-4444-555555555555"},` +
		`"line_items":[{"type":"custom","name":"Consulting","quantity":2,"unit_name":"hour",` +
		`"gross_amount":142.8,"tax_rate_percentage":19}],` +
		`"currency":"EUR","tax_type":"gross","shipping_type":"service",` +
		`"shipping_date":"2026-09-12T00:00:00+02:00"}`),
}, {
	Description: "An English invoice with a total discount for a tax-exempt supply within the EU",
	Arguments: json.RawMessage(`{"voucher_date":"2026-09-12T00:00:00+02:00",` +
		`"address":{"contact_id":"11111111-2222-3333-4444-555555555555"},` +
		`"line_items":[{"type":"custom","name":"Cable lock","quantity":2,"unit_name":"piece",` +
		`"net_amount":20,"tax_rate_percentage":0}],` +
		`"currency":"EUR","tax_type":"intraCommunitySupply","tax_type_note":"Tax-exempt intra-Community supply",` +
		`"total_discount_percentage":5,"language":"en","shipping_type":"delivery",` +
		`"shipping_date":"2026-09-12T00:00:00+02:00"}`),
}}

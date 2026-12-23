package lexware

import (
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// voucherDetails are the optional members the sales voucher drafts share.
type voucherDetails struct {
	Language                string      `json:"language,omitempty"`
	TaxSubType              string      `json:"tax_sub_type,omitempty"`
	TaxTypeNote             string      `json:"tax_type_note,omitempty"`
	TotalDiscountAbsolute   json.Number `json:"total_discount_absolute,omitempty"`
	TotalDiscountPercentage json.Number `json:"total_discount_percentage,omitempty"`
	// Invoices only. A pointer, because an empty reference is a request of its own.
	BuyerReference *string `json:"buyer_reference,omitempty"`
}

const (
	// detailProperties belong to every draft; discountProperties only to the types with a total discount.
	detailProperties = `"language":{"type":"string","enum":["de","en"]},` +
		`"tax_sub_type":{"type":"string","enum":["distanceSales","electronicServices"]},` +
		`"tax_type_note":{"type":"string","maxLength":4096}`
	discountProperties = `"total_discount_absolute":{"type":"number","minimum":0},` +
		`"total_discount_percentage":{"type":"number","minimum":0,"maximum":100}`
	taxTypeProperty = `"tax_type":{"type":"string","enum":["net","gross","vatfree","intraCommunitySupply",` +
		`"constructionService13b","externalService13b","thirdPartyCountryService","thirdPartyCountryDelivery"]}`
	buyerReferenceProperty = `"buyer_reference":{"type":"string","maxLength":255}`
)

var buyerReferenceArgument = capability.Argument{Name: "buyer_reference", Description: "Leitweg-ID of an XRechnung, " +
	"replacing the contact's for this invoice; an empty string makes a standard invoice; omit to use the contact's. " +
	"Needs an XRechnung contact as address.contact_id and tax_type net"}

// withXRechnung adds the xRechnung member only when a buyer reference was given, even an empty one.
func (d voucherDetails) withXRechnung(payload map[string]any) map[string]any {
	if d.BuyerReference != nil {
		payload["xRechnung"] = map[string]string{"buyerReference": *d.BuyerReference}
	}
	return payload
}

var deliveryTermsArgument = capability.Argument{Name: "delivery_terms", Description: "Delivery terms text, up to 4096 characters"}

var detailArguments = []capability.Argument{
	{Name: "language", Description: "Document language, de (Lexware's default) or en; also selects the default texts"},
	{Name: "tax_sub_type", Description: "distanceSales or electronicServices for a B2C customer in the EU; only with tax_type net or gross"},
	{Name: "tax_type_note", Description: "Note on the tax exemption, up to 4096 characters; not with tax_type net or gross; Lexware uses the organization's default when omitted"},
	{Name: "total_discount_absolute", Description: "Total discount as an amount with up to 2 decimals"},
	{Name: "total_discount_percentage", Description: "Total discount as a percentage from 0 to 100; without a total discount Lexware may apply the contact's default"},
}

var discountNames = []string{"total_discount_absolute", "total_discount_percentage"}

// checkTax refuses the tax members Lexware documents only for the other group of tax types.
func (d voucherDetails) checkTax(taxType string) error {
	taxed := taxType == "net" || taxType == "gross"
	if d.TaxSubType != "" && !taxed {
		return errors.New("tax_sub_type is only allowed with tax_type net or gross")
	}
	if d.TaxTypeNote != "" && taxed {
		return errors.New("tax_type_note is only allowed with a vat-free tax_type, not with net or gross")
	}
	return nil
}

func (d voucherDetails) taxConditions(taxType string) map[string]string {
	conditions := map[string]string{"taxType": taxType}
	if d.TaxSubType != "" {
		conditions["taxSubType"] = d.TaxSubType
	}
	if d.TaxTypeNote != "" {
		conditions["taxTypeNote"] = d.TaxTypeNote
	}
	return conditions
}

func (d voucherDetails) totalPrice(currency string) map[string]any {
	total := map[string]any{"currency": currency}
	if d.TotalDiscountAbsolute != "" {
		total["totalDiscountAbsolute"] = d.TotalDiscountAbsolute
	}
	if d.TotalDiscountPercentage != "" {
		total["totalDiscountPercentage"] = d.TotalDiscountPercentage
	}
	return total
}

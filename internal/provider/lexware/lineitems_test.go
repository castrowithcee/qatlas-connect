package lexware

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

var quotationTools = []string{"quotations.create", "quotations.issue"}

const (
	textLine   = `{"type":"text","name":"Note"}`
	alternated = `{"type":"text","name":"Note","alternative":true}`
)

func TestOptionalPositionsAndAlternativesAreSent(t *testing.T) {
	line := strings.TrimSuffix(articleLine, `}`)
	for _, tool := range quotationTools {
		t.Run(tool, func(t *testing.T) {
			core, bodies := draftCore(t), sentBodies(t)
			args := draftArgs(line+`,"optional":true},`+line+`,"sub_items":[`+line+`,"alternative":true}]}`,
				`,"expiration_date":"2026-10-12T00:00:00+02:00"`)
			if err := invokeDetail(core, tool, args); err != nil {
				t.Fatalf("Invoke() = %v", err)
			}
			id, price := `"id":"`+draftArticleID+`","name":"Consulting",`,
				`"type":"service","unitName":"hour","unitPrice":{"currency":"EUR","netAmount":120,"taxRatePercentage":19}}`
			want := `"lineItems":[{` + id + `"optional":true,"quantity":2,` + price + `,{` + id +
				`"quantity":2,"subItems":[{"alternative":true,` + id + `"quantity":2,` + price + `],` + price + `]`
			if len(*bodies) != 1 || !strings.Contains((*bodies)[0], want) {
				t.Errorf("bodies = %v, want %s", *bodies, want)
			}
		})
	}
}

// The expected bytes are those of a request from before these members existed.
func TestQuotationWithoutAlternativesIsUnchanged(t *testing.T) {
	want := `{"address":{"contactId":"` + invoiceID + `"},"expirationDate":"2026-10-12T00:00:00+02:00",` +
		`"lineItems":[{"name":"Note","type":"text"}],"shippingConditions":{"shippingType":"none"},` +
		`"taxConditions":{"taxType":"net"},"totalPrice":{"currency":"EUR"},"voucherDate":"2026-09-12T00:00:00+02:00"}`
	for _, tool := range quotationTools {
		core, bodies := draftCore(t), sentBodies(t)
		args := draftArgs(textLine, `,"expiration_date":"2026-10-12T00:00:00+02:00"`)
		if err := invokeDetail(core, tool, args); err != nil {
			t.Fatalf("%s: Invoke() = %v", tool, err)
		}
		if len(*bodies) != 1 || strings.TrimSpace((*bodies)[0]) != want {
			t.Errorf("%s: bodies = %v, want %s", tool, *bodies, want)
		}
	}
}

func TestInvalidAlternativesAreRefusedBeforeIO(t *testing.T) {
	refuse(t)
	core := draftCore(t)
	sub := func(items string) string { return `{"type":"text","name":"Note","sub_items":[` + items + `]}` }
	article := `{"type":"service","name":"A","quantity":1,"unit_name":"h","net_amount":1,"tax_rate_percentage":19,"alternative":true}`
	gross := `{"type":"custom","name":"A","quantity":1,"unit_name":"h","gross_amount":1,"tax_rate_percentage":19,"alternative":true}`
	refused := []string{
		alternated, sub(""), sub(textLine), sub(`{"type":"text","name":"Note","alternative":false}`),
		sub(`{"type":"text","name":"Note","alternative":true,"optional":false}`),
		sub(`{"type":"text","name":"Note","alternative":true,"sub_items":[` + alternated + `]}`),
		sub(article), sub(gross),
	}
	var calls [][2]string
	for _, tool := range quotationTools {
		for _, line := range refused {
			calls = append(calls, [2]string{tool, line})
		}
	}
	for _, call := range calls {
		args := draftArgs(call[1], `,"expiration_date":"2026-10-12T00:00:00+02:00"`)
		assertInvalid(t, core, call[0], args)
	}
	others := []string{sub(alternated), `{"type":"text","name":"Note","optional":true}`, alternated}
	for _, line := range others {
		for _, tool := range []string{"invoices.create", "invoices.issue", "order-confirmations.create",
			"order-confirmations.issue"} {
			assertInvalid(t, core, tool, draftArgs(line, ""))
		}
		assertInvalid(t, core, "dunnings.create", draftArgs(line, `,"preceding_voucher_id":"`+precedeID+`"`))
		for _, tool := range []string{"credit-notes.create", "credit-notes.issue"} {
			assertInvalid(t, core, tool, creditArgsLine(line))
		}
		for _, tool := range []string{"delivery-notes.create", "delivery-notes.issue"} {
			assertInvalid(t, core, tool, deliveryArgsLine(line))
		}
	}
}

func assertInvalid(t *testing.T, core *application.Core, tool string, args json.RawMessage) {
	t.Helper()
	err := invokeDetail(core, tool, args)
	var invalidRequest *provider.InvalidRequestError
	if !errors.As(err, &invalidRequest) {
		t.Errorf("%s %s: error = %v, want invalid-request", tool, args, err)
	}
}

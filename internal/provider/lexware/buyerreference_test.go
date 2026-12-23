package lexware

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

func TestBuyerReferenceIsSent(t *testing.T) {
	for _, tool := range []string{"invoices.create", "invoices.issue"} {
		t.Run(tool, func(t *testing.T) {
			core, bodies := draftCore(t), sentBodies(t)
			for _, value := range []string{"04011000-12345-34", ""} {
				if err := invokeDetail(core, tool, invoiceDetailArgs(`,"buyer_reference":"`+value+`"`)); err != nil {
					t.Fatalf("Invoke() = %v", err)
				}
				want := `"xRechnung":{"buyerReference":"` + value + `"}`
				if body := (*bodies)[len(*bodies)-1]; !strings.Contains(body, want) {
					t.Errorf("body = %s, want %s", body, want)
				}
			}
		})
	}
}

// The expected bytes are those of a request from before this member existed.
func TestInvoiceWithoutBuyerReferenceIsUnchanged(t *testing.T) {
	want := `{"address":{"contactId":"` + invoiceID + `"},"lineItems":[{"name":"Note","type":"text"}],` +
		`"shippingConditions":{"shippingType":"none"},"taxConditions":{"taxType":"net"},` +
		`"totalPrice":{"currency":"EUR"},"voucherDate":"2026-09-12T00:00:00+02:00"}`
	for _, tool := range []string{"invoices.create", "invoices.issue"} {
		core, bodies := draftCore(t), sentBodies(t)
		if err := invokeDetail(core, tool, draftArgs(`{"type":"text","name":"Note"}`, "")); err != nil {
			t.Fatalf("%s: Invoke() = %v", tool, err)
		}
		if len(*bodies) != 1 || strings.TrimSpace((*bodies)[0]) != want {
			t.Errorf("%s: bodies = %v, want %s", tool, *bodies, want)
		}
	}
}

func TestBuyerReferenceIsRefusedBeforeIO(t *testing.T) {
	refuse(t)
	core := draftCore(t)
	for _, tt := range detailVouchers {
		var invalid []string
		if !strings.HasPrefix(tt.tool, "invoices.") {
			invalid = append(invalid, `,"buyer_reference":"x"`)
		} else {
			invalid = append(invalid, `,"buyer_reference":1`, `,"buyer_reference":"`+strings.Repeat("x", 256)+`"`)
		}
		for _, extra := range invalid {
			err := invokeDetail(core, tt.tool, tt.args(extra))
			var invalidRequest *provider.InvalidRequestError
			if !errors.As(err, &invalidRequest) {
				t.Errorf("%s %s: error = %v, want invalid-request", tt.tool, extra, err)
			}
		}
	}
}

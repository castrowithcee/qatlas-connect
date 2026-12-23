package lexware

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

func TestOrderConfirmationDeliveryTermsAreSent(t *testing.T) {
	for _, tool := range []string{"order-confirmations.create", "order-confirmations.issue"} {
		t.Run(tool, func(t *testing.T) {
			core, bodies := draftCore(t), sentBodies(t)
			if err := invokeDetail(core, tool, invoiceDetailArgs(`,"delivery_terms":"Free delivery"`)); err != nil {
				t.Fatalf("Invoke() = %v", err)
			}
			if len(*bodies) != 1 || !strings.Contains((*bodies)[0], `"deliveryTerms":"Free delivery"`) {
				t.Errorf("bodies = %v, want the delivery terms", *bodies)
			}
		})
	}
}

// The expected bytes are those of a request from before this member existed.
func TestOrderConfirmationWithoutDeliveryTermsIsUnchanged(t *testing.T) {
	want := `{"address":{"contactId":"` + invoiceID + `"},"lineItems":[{"name":"Note","type":"text"}],` +
		`"shippingConditions":{"shippingType":"none"},"taxConditions":{"taxType":"net"},` +
		`"totalPrice":{"currency":"EUR"},"voucherDate":"2026-09-12T00:00:00+02:00"}`
	for _, tool := range []string{"order-confirmations.create", "order-confirmations.issue"} {
		core, bodies := draftCore(t), sentBodies(t)
		if err := invokeDetail(core, tool, draftArgs(`{"type":"text","name":"Note"}`, "")); err != nil {
			t.Fatalf("%s: Invoke() = %v", tool, err)
		}
		if len(*bodies) != 1 || strings.TrimSpace((*bodies)[0]) != want {
			t.Errorf("%s: bodies = %v, want %s", tool, *bodies, want)
		}
	}
}

func TestDeliveryTermsAreRefusedForOtherVouchers(t *testing.T) {
	refuse(t)
	core := draftCore(t)
	for _, tt := range detailVouchers {
		if strings.HasPrefix(tt.tool, "order-confirmations.") || strings.HasPrefix(tt.tool, "delivery-notes.") {
			continue
		}
		err := invokeDetail(core, tt.tool, tt.args(`,"delivery_terms":"x"`))
		var invalidRequest *provider.InvalidRequestError
		if !errors.As(err, &invalidRequest) {
			t.Errorf("%s: error = %v, want invalid-request", tt.tool, err)
		}
	}
}

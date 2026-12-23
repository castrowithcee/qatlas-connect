package lexware

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// Without a connection and a secret resolver, Open fails with provider-error, so an invalid-request proves
// that the handler refused the arguments before both.
func TestWriteHandlersReportArgumentErrorsAsInvalidRequest(t *testing.T) {
	refuse(t)
	deleteSubscription := eventSubscriptionHandler("delete event subscription",
		func(context.Context, *Client, string) (any, error) { return nil, nil })
	const contact = `{"roles":{"customer":true},"person":{"last_name":"M"},"company":{"name":"C"}}`
	const contactUpdate = `{"id":"` + contactID + `","person":{"last_name":"M"},"company":{"name":"C"}}`
	const upload = `{"id":"` + existingVoucher + `","local_path":"receipt.txt"}`
	badPeriod := strings.Replace(string(draftArgs(articleLine, "")), `"shipping_type":"none"`,
		`"shipping_type":"serviceperiod","shipping_date":"2026-09-12T00:00:00+02:00"`, 1)
	tests := []struct {
		name    string
		handler capability.Handler
		args    string
		message string
	}{
		{"draft", invokeInvoicesCreate, badPeriod, "shipping_end_date is required"},
		{"issue", invokeInvoicesIssue, badPeriod, "shipping_end_date is required"},
		{"article create", invokeArticlesCreate, `{"title":"T","type":"PRODUCT","unit_name":"u","price":{"leading_price":"NET","gross_price":1,"tax_rate":19}}`,
			"price.net_price is required"},
		{"article update", invokeArticlesUpdate, `{"id":"` + articleID + `","price":{"leading_price":"GROSS","net_price":1,"tax_rate":19}}`,
			"price.gross_price is required"},
		{"article delete", invokeArticlesDelete, `{"id":"x"}`, "must be a UUID"},
		{"contact create", invokeContactsCreate, contact, "either a person or a company"},
		{"contact update", invokeContactsUpdate, contactUpdate, "either a person or a company"},
		{"voucher create", invokeVouchersCreate, voucherArgs(""), "exactly one of contact_id"},
		{"voucher book by fields", invokeVouchersBook, voucherArgs(""), "exactly one of contact_id"},
		{"voucher book by id and fields", invokeVouchersBook, `{"id":"` + existingVoucher + `","type":"salesinvoice"}`, "not both"},
		{"voucher update", invokeVouchersUpdate, `{"id":"` + existingVoucher + `",` + voucherArgs("")[1:], "exactly one of contact_id"},
		{"file upload", invokeFilesUpload, `{"local_path":"receipt.txt"}`, "must be a pdf"},
		{"file attach", invokeVouchersAttach, upload, "must be a pdf"},
		{"event subscription delete", deleteSubscription, `{"id":"x"}`, "must be a UUID"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.handler(context.Background(), nil, nil, nil, json.RawMessage(tt.args))
			var invalid *provider.InvalidRequestError
			if !errors.As(err, &invalid) || !strings.Contains(invalid.Message, tt.message) {
				t.Errorf("error = %v, want an invalid-request with %q", err, tt.message)
			}
		})
	}
}

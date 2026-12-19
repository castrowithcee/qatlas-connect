package lexware

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const (
	grossLine = `{"type":"custom","name":"Consulting","quantity":2,"unit_name":"hour","gross_amount":142.8,"tax_rate_percentage":19}`
	netLine   = `{"type":"custom","name":"Consulting","quantity":2,"unit_name":"hour","net_amount":120,"tax_rate_percentage":19}`
)

// priceOperations lists the eleven tools that take line_items with a price, with a connection that offers each.
func priceOperations() []struct {
	operation, connection string
	args                  func(extra string) json.RawMessage
} {
	type op = struct {
		operation, connection string
		args                  func(extra string) json.RawMessage
	}
	ops := []op{{"lexware.dunnings.create", "lexware-creator", func(extra string) json.RawMessage {
		return draftArgs(articleLine, `,"preceding_voucher_id":"`+precedeID+`"`+extra)
	}}}
	for _, tt := range issueCases() {
		ops = append(ops, op{tt.draft, "lexware-creator", tt.args}, op{tt.issue, "lexware-issuer", tt.args})
	}
	return ops
}

// withPrice swaps the article position and tax type of valid arguments.
func withPrice(args json.RawMessage, line, taxType string) json.RawMessage {
	s := strings.Replace(string(args), articleLine, line, 1)
	s = strings.Replace(s, `{"type":"material","id":"`+draftArticleID+`","name":"Bolt","quantity":3,"unit_name":"piece"}`, line, 1)
	return json.RawMessage(strings.Replace(s, `"tax_type":"net"`, `"tax_type":"`+taxType+`"`, 1))
}

func TestGrossVoucherSendsGrossAmountAndNetVoucherStaysNet(t *testing.T) {
	for _, tt := range priceOperations() {
		for _, c := range []struct{ taxType, line, key, other string }{
			{"gross", grossLine, "grossAmount", "netAmount"},
			{"net", netLine, "netAmount", "grossAmount"},
			{"vatfree", netLine, "netAmount", "grossAmount"},
		} {
			t.Run(tt.operation+" "+c.taxType, func(t *testing.T) {
				core := draftCore(t)
				var body map[string]any
				serve(t, func(request *http.Request) (*http.Response, error) {
					_ = json.NewDecoder(request.Body).Decode(&body)
					return jsonResponse(http.StatusCreated, draftReply), nil
				})
				args := withPrice(tt.args(""), strings.Replace(c.line, `"type":"custom"`, `"type":"custom","currency":"EUR"`, 1), c.taxType)
				if err := invokeOn(core, tt.connection, tt.operation, args, true); err != nil {
					t.Fatalf("Invoke() = %v", err)
				}
				item := body["lineItems"].([]any)[0].(map[string]any)
				price := item["unitPrice"].(map[string]any)
				if _, ok := price[c.other]; ok || price[c.key] == nil || price["currency"] != "EUR" || price["taxRatePercentage"] != json.Number("19") && price["taxRatePercentage"] != float64(19) {
					t.Errorf("unitPrice = %v, want %s only", price, c.key)
				}
			})
		}
	}
}

func TestWrongUnitPriceForTheTaxTypeIsRefusedBeforeTheNetwork(t *testing.T) {
	refuse(t)
	for _, tt := range priceOperations() {
		for _, c := range []struct{ taxType, line, name string }{
			{"gross", netLine, "gross_amount"},
			{"net", grossLine, "net_amount"},
			{"vatfree", grossLine, "net_amount"},
			{"gross", strings.Replace(grossLine, `"gross_amount":142.8,`, "", 1), "gross_amount"},
		} {
			t.Run(tt.operation+" "+c.taxType+" "+c.name, func(t *testing.T) {
				core := draftCore(t)
				err := invokeOn(core, tt.connection, tt.operation, withPrice(tt.args(""), c.line, c.taxType), true)
				if err == nil || !strings.Contains(err.Error(), c.name) {
					t.Fatalf("Invoke() = %v, want a refusal naming %s", err, c.name)
				}
			})
		}
	}
}

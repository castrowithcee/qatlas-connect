package seatable

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-kit/redact"
)

func TestApplyDefaultIsSentOnlyWhenChosen(t *testing.T) {
	calls := serveBatch(t, http.StatusOK, `{"inserted_row_count":1}`)
	stubLimiter(t, salesToken)
	cfg := coreConfig()
	cfg.Connections["create"] = config.Connection{Service: "sea-cloud", Credential: "sales-reader",
		Targets: []string{"Kunden"}, Effects: []config.Effect{config.EffectCreate}}
	red := &redact.Redactor{}
	core := application.New(registry(t), cfg, resolver(red), red)

	for operation, values := range map[string]string{
		"seatable.base.rows.create":       `"values":{"Name":"a"}`,
		"seatable.base.rows.batch-create": `"rows":[{"Name":"a"}]`,
	} {
		invoke := func(extra string) error {
			_, err := core.Invoke(context.Background(), application.InvokeRequest{Operation: operation,
				Connection: "create", Arguments: json.RawMessage(`{` + values + extra + `}`), Confirmed: true})
			return err
		}
		for extra, want := range map[string]string{
			"":                       `{"rows":[{"Name":"a"}],"table_name":"Kunden"}`,
			`,"apply_default":true`:  `{"apply_default":true,"rows":[{"Name":"a"}],"table_name":"Kunden"}`,
			`,"apply_default":false`: `{"apply_default":false,"rows":[{"Name":"a"}],"table_name":"Kunden"}`,
		} {
			*calls = nil
			if err := invoke(extra); err != nil {
				t.Fatalf("%s%s = %v", operation, extra, err)
			}
			if len(*calls) != 1 || (*calls)[0].method != http.MethodPost || (*calls)[0].raw != want {
				t.Errorf("%s%s calls = %+v, want %s", operation, extra, *calls, want)
			}
		}
		*calls = nil
		if err := invoke(`,"apply_default":"yes"`); application.ErrorCode(err) != "invalid-request" || len(*calls) != 0 {
			t.Errorf("%s bad apply_default = %v, calls = %d", operation, err, len(*calls))
		}
	}
}

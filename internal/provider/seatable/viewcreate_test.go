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

func TestViewCreateSendsTypeAndLockOnlyWhenChosen(t *testing.T) {
	calls := serveViews(t, http.StatusOK, `{"success":true}`)
	stubLimiter(t, salesToken)
	cfg := coreConfig()
	cfg.Connections["create"] = config.Connection{Service: "sea-cloud", Credential: "sales-reader",
		Targets: []string{"Kunden"}, Effects: []config.Effect{config.EffectCreate}}
	red := &redact.Redactor{}
	core := application.New(registry(t), cfg, resolver(red), red)
	invoke := func(arguments string) error {
		_, err := core.Invoke(context.Background(), application.InvokeRequest{Operation: "seatable.base.views.create",
			Connection: "create", Arguments: json.RawMessage(arguments), Confirmed: true})
		return err
	}

	for arguments, want := range map[string]string{
		`{"name":"Offen"}`:                                   `{"name":"Offen"}`,
		`{"name":"Offen","is_locked":false}`:                 `{"is_locked":false,"name":"Offen"}`,
		`{"name":"Offen","type":"table"}`:                    `{"name":"Offen","type":"table"}`,
		`{"name":"Offen","type":"archive","is_locked":true}`: `{"is_locked":true,"name":"Offen","type":"archive"}`,
	} {
		*calls = nil
		if err := invoke(arguments); err != nil {
			t.Fatalf("%s = %v", arguments, err)
		}
		if len(*calls) != 1 || (*calls)[0].method != http.MethodPost {
			t.Fatalf("%s calls = %+v", arguments, *calls)
		}
		if got, _ := json.Marshal((*calls)[0].body); string(got) != want {
			t.Errorf("%s sent %s, want %s", arguments, got, want)
		}
	}

	*calls = nil
	for _, arguments := range []string{`{"name":"Offen","type":"kanban"}`, `{"name":"Offen","type":""}`,
		`{"name":"Offen","is_locked":"yes"}`} {
		if err := invoke(arguments); application.ErrorCode(err) != "invalid-request" {
			t.Errorf("%s = %v", arguments, err)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("requests = %+v", *calls)
	}
}

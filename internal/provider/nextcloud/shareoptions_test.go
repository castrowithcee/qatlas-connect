package nextcloud

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

func TestSharesCreateSendsTheOptionsOnlyWhenGiven(t *testing.T) {
	calls := serve(t, func(*http.Request) (*http.Response, error) {
		return ocsResponse(200, answerShare("7", "0", "/Reports/a.txt", "1")), nil
	})
	args := obj{"type": "user", "path": "a.txt", "share_with": "bob"}
	if _, err := runShare(createShareTool, args); err != nil {
		t.Fatal(err)
	}
	args["send_mail"] = false
	args["attributes"] = []obj{{"scope": "permissions", "key": "download", "value": false}}
	if _, err := runShare(createShareTool, args); err != nil {
		t.Fatal(err)
	}
	plain, full := formOf(t, (*calls)[0]), formOf(t, (*calls)[1])
	if plain.Has("sendMail") || plain.Has("attributes") || len(plain) != 4 {
		t.Errorf("plain form = %v", plain)
	}
	if full.Get("sendMail") != "false" || len(full) != 6 ||
		full.Get("attributes") != `[{"scope":"permissions","key":"download","value":false}]` {
		t.Errorf("full form = %v", full)
	}
}

func TestSharesCreateRefusesOtherOptionsBeforeAnyRequest(t *testing.T) {
	calls := serve(t, func(*http.Request) (*http.Response, error) { return status(500), nil })
	download := obj{"scope": "permissions", "key": "download", "value": false}
	for _, extra := range []obj{
		{"attributes": []obj{}},
		{"attributes": []obj{download, download}},
		{"attributes": []obj{{"scope": "fileRequest", "key": "enabled", "value": true}}},
		{"attributes": []obj{{"scope": "shareWith", "key": "emails", "value": true}}},
		{"attributes": []obj{{"scope": "permissions", "key": "download"}}},
		{"type": "group", "send_mail": true},
	} {
		args := obj{"type": "user", "path": "a.txt", "share_with": "bob"}
		for key, value := range extra {
			args[key] = value
		}
		if _, err := runShare(createShareTool, args); !errors.As(err, new(*application.InvalidRequestError)) {
			t.Errorf("args %v: accepted", args)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("calls = %v", *calls)
	}
}

func TestSharesCreateSummaryNamesTheMail(t *testing.T) {
	raw := func(mail string) json.RawMessage {
		return json.RawMessage(`{"type":"user","path":"a.txt","share_with":"bob"` + mail + `}`)
	}
	if got := sharesCreateSummary(raw(`,"send_mail":true`)); !strings.Contains(got, "e-mail") {
		t.Errorf("summary = %q", got)
	}
	for _, mail := range []string{"", `,"send_mail":false`} {
		if got := sharesCreateSummary(raw(mail)); got != "" {
			t.Errorf("summary for %q = %q", mail, got)
		}
	}
}

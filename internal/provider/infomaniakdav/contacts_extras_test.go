package infomaniakdav

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

func TestContactsCreateWritesNicknamesAndCategories(t *testing.T) {
	calls := serve(t, writeFake(t, func(*http.Request) (*http.Response, error) { return empty(201, "n1"), nil }))
	if _, err := invokeContactWrite(invokeContactsCreate, `{`+baseContact+
		`,"nicknames":["Ada","a;b"],"categories":["x,y","z"]}`); err != nil {
		t.Fatal(err)
	}
	body := writesOf(calls)[0].body
	for _, line := range []string{"NICKNAME:Ada", "NICKNAME:a;b", "CATEGORIES:x\\,y", "CATEGORIES:z"} {
		if !strings.Contains(body, "\r\n"+line+"\r\n") {
			t.Errorf("missing line %q in\n%s", line, body)
		}
	}
}

func TestContactsCreateWithoutExtrasAddsNothing(t *testing.T) {
	calls := serve(t, writeFake(t, func(*http.Request) (*http.Response, error) { return empty(201, "n1"), nil }))
	if _, err := invokeContactWrite(invokeContactsCreate, `{`+baseContact+`}`); err != nil {
		t.Fatal(err)
	}
	if body := writesOf(calls)[0].body; strings.Contains(body, "NICKNAME") || strings.Contains(body, "CATEGORIES") {
		t.Errorf("unexpected extras in\n%s", body)
	}
}

func TestContactsCreateRefusesInvalidExtrasBeforeAnyIO(t *testing.T) {
	calls := serve(t, writeFake(t, nil))
	for _, extra := range []string{
		`"nicknames":["a\r\nEMAIL:x@example.org"]`, `"nicknames":[""]`, `"categories":["a\u0000"]`,
		`"categories":["` + strings.Repeat("a", 65) + `"]`,
		`"categories":[` + strings.Repeat(`"a",`, 20) + `"a"]`,
	} {
		if _, err := invokeContactWrite(invokeContactsCreate, `{`+baseContact+`,`+extra+`}`); !errors.As(err, new(*application.InvalidRequestError)) {
			t.Errorf("%s was accepted", extra)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("calls = %d, want none", len(*calls))
	}
}

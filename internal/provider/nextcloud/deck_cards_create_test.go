package nextcloud

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

const createArgs = `{"board_id":"2","stack_id":"6","title":"x"`

func TestDeckCardsCreateSendsStartDateAndColor(t *testing.T) {
	answer := `{"id":30,"stackId":6,"title":"x","type":"plain","order":0,"startdate":"2026-11-15T09:00:00+00:00",` +
		`"color":"FF0000","owner":"dora"}`
	for name, tc := range map[string]struct{ args, answer, body, notApplied string }{
		"applied": {`,"startdate":"2026-11-15T10:00:00+01:00","color":"ff0000"}`, answer,
			`{"title":"x","type":"plain","order":0,"description":"","startdate":"2026-11-15T10:00:00+01:00","color":"ff0000"}`, ""},
		"ignored by an older Deck": {`,"startdate":"2026-11-15T10:00:00+01:00","color":"ff0000"}`,
			`{"id":30,"stackId":6,"title":"x"}`,
			`{"title":"x","type":"plain","order":0,"description":"","startdate":"2026-11-15T10:00:00+01:00","color":"ff0000"}`,
			`"not_applied":["startdate","color"]`},
		"without both": {`}`, answer, `{"title":"x","type":"plain","order":0,"description":""}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			calls := cardServer(t, func(*http.Request) (*http.Response, error) {
				return jsonResponse(http.StatusOK, tc.answer), nil
			})
			result, err := deckCardWrite(t, []string{"deck/2"}, deckCardsCreate.ID, createArgs+tc.args, true)
			if err != nil {
				t.Fatal(err)
			}
			if len(*calls) != 2 || (*calls)[1].body != tc.body {
				t.Fatalf("calls = %+v\nwant body %s", *calls, tc.body)
			}
			if got := strings.Contains(string(result), "not_applied"); got != (tc.notApplied != "") ||
				!strings.Contains(string(result), tc.notApplied) {
				t.Errorf("result = %s", result)
			}
		})
	}
}

func TestDeckCardsCreateRefusesBadStartDateAndColor(t *testing.T) {
	calls := serve(t, func(*http.Request) (*http.Response, error) {
		t.Error("the provider was contacted")
		return status(http.StatusInternalServerError), nil
	})
	for _, args := range []string{`,"startdate":"tomorrow"}`, `,"startdate":""}`, `,"color":"#ff0000"}`, `,"color":"red"}`} {
		if _, err := deckCardWrite(t, []string{"deck/2"}, deckCardsCreate.ID, createArgs+args, true); !errors.As(err, new(*application.InvalidRequestError)) {
			t.Errorf("%s was accepted", args)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("requests = %d, want none", len(*calls))
	}
}

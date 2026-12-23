package nextcloud

import (
	"errors"
	"net/http"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

func TestNotesCreateSendsTheModificationTime(t *testing.T) {
	f := serveNotes(t, nil, false, storedNote(7, "C"))
	if _, err := noteWrite(t, noteWriteTools, notesCreate.ID,
		`{"title":"T","category":"C","modified_at":"2026-11-15T10:00:00+01:00"}`, true); err != nil {
		t.Fatal(err)
	}
	if got, want := f.sent(t).body, `{"title":"T","category":"C","modified":1794733200}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestNotesCreateRefusesABadModificationTimeBeforeAnyRequest(t *testing.T) {
	calls := serve(t, func(*http.Request) (*http.Response, error) {
		t.Error("the provider was contacted")
		return nil, errors.New("unreachable")
	})
	for _, value := range []string{"yesterday", "", "1794733200", "1970-01-01T00:00:00Z"} {
		if _, err := noteWrite(t, noteWriteTools, notesCreate.ID,
			`{"title":"T","category":"C","modified_at":"`+value+`"}`, true); !errors.As(err, new(*application.InvalidRequestError)) {
			t.Errorf("%q was accepted", value)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("requests = %d, want none", len(*calls))
	}
}

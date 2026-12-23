package nextcloud

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

const contactExtrasBase = `{"addressbook":"contacts","name":"Ada Example"`

func contactExtrasFixture(t *testing.T) *[]call {
	t.Helper()
	calls, _ := contactFixture(t, plainCard, func() (*http.Response, error) {
		return eventChanged(http.StatusCreated, "n1"), nil
	})
	return calls
}

func createdContactBody(t *testing.T, extra string) string {
	t.Helper()
	calls := contactExtrasFixture(t)
	if _, err := contactWrite(t, contactTools, []string{"addressbook"}, contactsCreate.ID, contactExtrasBase+extra+"}", true); err != nil {
		t.Fatal(err)
	}
	return (*calls)[len(*calls)-1].body
}

func TestContactsCreateWritesNicknamesAndCategories(t *testing.T) {
	body := createdContactBody(t, `,"nicknames":["Ada","a;b"],"categories":["x,y","z"]`)
	for _, line := range []string{"NICKNAME:Ada", "NICKNAME:a;b", "CATEGORIES:x\\,y", "CATEGORIES:z"} {
		if !strings.Contains(body, "\r\n"+line+"\r\n") {
			t.Errorf("missing line %q in\n%s", line, body)
		}
	}
}

func TestContactsCreateWithoutExtrasAddsNothing(t *testing.T) {
	if body := createdContactBody(t, ""); strings.Contains(body, "NICKNAME") || strings.Contains(body, "CATEGORIES") {
		t.Errorf("unexpected extras in\n%s", body)
	}
}

func TestContactExtrasAreRefusedBeforeAnyRequest(t *testing.T) {
	calls := contactExtrasFixture(t)
	update := strings.TrimSuffix(contactUpdateArgs, "}")
	for operation, args := range map[string][]string{
		contactsCreate.ID: {
			contactExtrasBase + `,"nicknames":["a\r\nEMAIL:x@example.org"]}`,
			contactExtrasBase + `,"categories":["` + strings.Repeat("a", 65) + `"]}`,
		},
		contactsUpdate.ID: {update + `,"nicknames":["Ada"]}`, update + `,"categories":["z"]}`},
	} {
		for _, arg := range args {
			_, err := contactWrite(t, contactTools, []string{"addressbook"}, operation, arg, true)
			var invalid *application.InvalidRequestError
			if !errors.As(err, &invalid) {
				t.Errorf("%s %s: err = %v, want a refusal", operation, arg, err)
			}
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("calls = %d, want none", len(*calls))
	}
}

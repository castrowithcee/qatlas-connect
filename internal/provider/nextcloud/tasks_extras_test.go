package nextcloud

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

const taskExtrasBase = `{"calendar":"tasks","title":"Send invoice"`

func taskExtrasFixture(t *testing.T) *[]call {
	t.Helper()
	calls, _ := taskFixture(t, taskStore{}, func() (*http.Response, error) {
		return eventChanged(http.StatusCreated, "n1"), nil
	})
	return calls
}

func createdTaskBody(t *testing.T, extra string) string {
	t.Helper()
	calls := taskExtrasFixture(t)
	if _, err := eventWrite(t, taskTools, []string{"calendar"}, tasksCreate.ID, taskExtrasBase+extra+"}", true); err != nil {
		t.Fatal(err)
	}
	return (*calls)[len(*calls)-1].body
}

func TestTasksCreateWritesStartLocationAndURL(t *testing.T) {
	for extra, lines := range map[string][]string{
		`,"start":"2026-03-09T09:00:00+01:00","due":"2026-03-09T08:00:01Z","location":"a, b",` +
			`"url":"https://example.com/a?b=1,2;3"`: {"DTSTART:20260309T080000Z", "DUE:20260309T080001Z",
			"LOCATION:a\\, b", "URL:https://example.com/a?b=1,2;3"},
		`,"start":"2026-03-09","due":"2026-03-10"`: {"DTSTART;VALUE=DATE:20260309", "DUE;VALUE=DATE:20260310"},
	} {
		data := createdTaskBody(t, extra)
		for _, line := range lines {
			if !strings.Contains(data, "\r\n"+line+"\r\n") {
				t.Errorf("missing line %q in\n%s", line, data)
			}
		}
	}
}

func TestTasksCreateWithoutExtrasAddsNothing(t *testing.T) {
	data := createdTaskBody(t, "")
	for _, name := range []string{"DTSTART", "LOCATION", "URL"} {
		if strings.Contains(data, name) {
			t.Errorf("unexpected %s in\n%s", name, data)
		}
	}
}

func TestTaskExtrasAreRefusedBeforeAnyRequest(t *testing.T) {
	calls := taskExtrasFixture(t)
	update := strings.TrimSuffix(taskUpdateArgs, "}")
	for operation, args := range map[string][]string{
		tasksCreate.ID: {
			taskExtrasBase + `,"start":"tomorrow!!"}`,
			taskExtrasBase + `,"start":"2026-03-09","due":"2026-03-10T09:00:00Z"}`,
			taskExtrasBase + `,"start":"2026-03-10","due":"2026-03-10"}`,
			taskExtrasBase + `,"start":"2026-03-10T10:00:00Z","due":"2026-03-10T09:00:00Z"}`,
			taskExtrasBase + `,"location":"a\u0000"}`,
			taskExtrasBase + `,"url":"https://example.com/\r\nX-A:1"}`,
		},
		tasksUpdate.ID: {
			update + `,"start":"2026-03-09"}`, update + `,"location":"a"}`, update + `,"url":"https://example.com/a"}`,
		},
	} {
		for _, arg := range args {
			_, err := eventWrite(t, taskTools, []string{"calendar"}, operation, arg, true)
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

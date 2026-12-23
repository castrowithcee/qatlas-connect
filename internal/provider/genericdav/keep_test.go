package genericdav

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

func TestCreatedThenUpdatedWithTheRequiredArgumentsLosesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		create, update capability.Handler
		createArgs     string
		updateArgs     string
		path           string
	}{
		"event": {tools.EventsCreate, tools.EventsUpdate,
			`{"calendar":"work","summary":"Review","start":"2026-03-10T09:00:00Z","end":"2026-03-10T10:00:00Z",` +
				`"description":"d","location":"l","status":"TENTATIVE","rrule":"FREQ=DAILY;COUNT=2",` +
				`"organizer":{"address":"bo@example.org"},"attendees":[{"address":"al@example.org"}]}`,
			`{"calendar":"work","id":"standup.ics","etag":"e1","summary":"Review","start":"2026-03-10T09:00:00Z"}`, eventPath},
		"task": {tools.TasksCreate, tools.TasksUpdate,
			`{"calendar":"tasks","title":"Send invoice","description":"d","status":"IN-PROCESS","priority":3,` +
				`"percent":40,"due":"2026-03-10","categories":["a"]}`,
			`{"calendar":"tasks","id":"a.ics","etag":"e1","title":"Send invoice"}`, taskPath},
		"contact": {tools.ContactsCreate, tools.ContactsUpdate,
			`{"addressbook":"main","name":"Ada","structured_name":{"family":"L"},"emails":[{"value":"a@example.org"}],` +
				`"phones":[{"value":"1"}],"addresses":[{"street":"s"}],"organization":"o","title":"t",` +
				`"birthday":"2000-01-02","note":"n","urls":["https://example.com"]}`,
			`{"addressbook":"main","id":"ada.vcf","etag":"e1","name":"Ada"}`, cardPath},
	} {
		t.Run(name, func(t *testing.T) {
			f := writeFake(t, nil)
			if _, err := invoke(t, f, tc.create, allTargets, tc.createArgs); err != nil {
				t.Fatalf("create = %v", err)
			}
			created := writes(f)[0].body
			f = writeFake(t, map[string]reply{"GET " + tc.path: {200, created, ""}})
			if _, err := invoke(t, f, tc.update, allTargets, tc.updateArgs); err != nil {
				t.Fatalf("update = %v", err)
			}
			updated := writes(f)[0].body
			for _, line := range strings.Split(created, "\r\n") {
				rewritten := strings.HasPrefix(line, "DTSTAMP") || strings.HasPrefix(line, "LAST-MODIFIED") ||
					strings.HasPrefix(line, "SEQUENCE")
				if !rewritten && !strings.Contains(updated, line) {
					t.Errorf("lost %q in\n%s", line, updated)
				}
			}
		})
	}
}

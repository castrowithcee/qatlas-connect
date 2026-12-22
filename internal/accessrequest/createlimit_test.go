package accessrequest

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestOpenDropsCreateRequestsNotInTheFormOfCheckCreate(t *testing.T) {
	f := createFixture(t)
	file := "version: 1\nrequests:\n"
	for i, entry := range []struct{ name, tool, target string }{
		{"good", "fake.pages.get", "spaces/A"},
		{"gone-from-catalog", "fake.pages.gone", "spaces/A"},
		{"good-prefix", "fake.gone.*", "spaces/A"},
		{"bidi-tool", `fake.pages.\u202eteg`, "spaces/A"},
		{"bidi-prefix", `fake.\u202esegap.*`, "spaces/A"},
		{`bidi-\u202ename`, "fake.pages.get", "spaces/A"},
		{"bad-target", "fake.pages.get", `spaces\u202e/A`},
	} {
		file += fmt.Sprintf("  - id: %032x\n    kind: create-connection\n    connection: \"%s\"\n    provider: fake\n"+
			"    targets: [\"%s\"]\n    tools: [\"%s\"]\n    requested_at: %s\n    expires_at: %s\n",
			i+1, entry.name, entry.target, entry.tool, epoch.Format("2006-01-02T15:04:05Z"),
			epoch.Add(Lifetime).Format("2006-01-02T15:04:05Z"))
	}
	if err := os.WriteFile(f.q.Path(), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	open, events := f.open(t)
	var names []string
	for _, r := range open {
		names = append(names, r.Connection)
	}
	if got := strings.Join(names, ","); got != "good,gone-from-catalog,good-prefix" || len(events) != 4 {
		t.Fatalf("open = %q, events = %+v", got, events)
	}
	if again, events := f.open(t); len(again) != 3 || len(events) != 0 {
		t.Fatalf("second open = %+v, %+v", again, events)
	}
}

func TestAddCreateStopsAtTheOpenLimit(t *testing.T) {
	f := createFixture(t)
	for i := range MaxOpenCreate {
		if _, err := f.q.Add(f.env, createInput(fmt.Sprintf("c%d", i), nil, "fake.pages.get")); err != nil {
			t.Fatal(err)
		}
	}
	var invalid *InvalidError
	if _, err := f.q.Add(f.env, createInput("one-more", nil, "fake.pages.get")); !errors.As(err, &invalid) ||
		!strings.Contains(invalid.Message, "stop and tell the user") {
		t.Fatalf("Add past the limit = %v", err)
	}
	if _, err := f.q.Add(f.env, createInput("c0", nil, "fake.pages.list")); err != nil {
		t.Fatalf("repeating an open request: %v", err)
	}
	f.add(t, "listed", "fake.pages.delete")
	if open, _ := f.open(t); len(open) != MaxOpenCreate+1 {
		t.Fatalf("open = %d", len(open))
	}
}

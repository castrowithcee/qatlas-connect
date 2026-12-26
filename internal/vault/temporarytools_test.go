package vault

import (
	"slices"
	"testing"
)

func temporary(tool, until string, effects ...string) TemporaryTool {
	return TemporaryTool{Tool: tool, Until: until, Effects: effects}
}

// A scope without temporary tools keeps the fingerprint it had before they existed; the values were computed
// outside this code. The order of the entries means nothing, and each part of one counts.
func TestFingerprintOfTemporaryTools(t *testing.T) {
	const plain = "eebc314d3ab81cb82ac90a04ca629c4ccb8de07d59d139ce6a4f209a883f94c8"
	full := Scope{Connection: "work", Credential: "c", Provider: "p", Origin: "https://p.example.test",
		Effects: []string{"update", "read"}, Targets: []string{"b", "a"}, Tools: []string{"p.b.*", "p.a.get"},
		Exclude: []string{"x"}, Paths: []string{"/srv/p"}, FilesRead: []string{"/srv/in"}, FilesWrite: []string{"/srv/out"},
		Forward: []ForwardSecret{{Name: "f", Fields: []string{"b", "a"}}}, ActiveUntil: limitSoon,
		ServiceAccount: "s", CACertificates: []string{"aa"}}
	empty := wikiScope()
	empty.TemporaryTools = []TemporaryTool{}
	for want, scope := range map[string]Scope{
		plain: wikiScope(),
		"d946db8de7960a1bf06ae411b464c12a121d88c1a8d8a169f44dde976fb5dd48": full,
	} {
		if got := Fingerprint(scope, "id-1"); got != want {
			t.Errorf("Fingerprint() = %s, want %s from before temporary tools", got, want)
		}
	}
	if got := Fingerprint(empty, "id-1"); got != plain {
		t.Errorf("an empty list changes the fingerprint to %s", got)
	}

	with := func(entries ...TemporaryTool) string {
		scope := wikiScope()
		scope.TemporaryTools = entries
		return Fingerprint(scope, "id-1")
	}
	a, b := temporary("p.a", limitSoon, "read", "update"), temporary("p.b", limitSoon, "read")
	if with(a, b) != with(b, temporary("p.a", limitSoon, "update", "read")) {
		t.Error("the order of the entries changes the fingerprint")
	}
	seen := map[string]bool{plain: true}
	for _, entry := range []TemporaryTool{a, b, temporary("p.a", limitLater, "read", "update"), temporary("p.a", limitSoon, "read")} {
		if got := with(entry); seen[got] {
			t.Errorf("%+v has the fingerprint of another scope", entry)
		} else {
			seen[got] = true
		}
	}
}

// temporaryChange asks a token whose model is "vorbild" to approve the connection "child" as next, approved
// before as old, or never where old is nil, and returns the decision.
func temporaryChange(t *testing.T, vorbild Scope, old *Scope, next Scope) TokenChange {
	t.Helper()
	v := tokenVault(t)
	approved := []Scope{vorbild}
	if old != nil {
		approved = append(approved, *old)
	}
	approveScopes(t, v, approved...)
	token := createToken(t, v, "agent", "vorbild")
	result, err := v.ApproveWithToken(token.Value, []Scope{vorbild, next}, nil, limitNow)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Changes) != 1 {
		t.Fatalf("changes = %+v, want the one of child", result.Changes)
	}
	return result.Changes[0]
}

// No token approves more of a temporary tool than a person approved for the connection itself, also where its model
// holds the very same entry. Dropping or shortening one is covered.
func TestTokenNeverCoversMoreOfATemporaryTool(t *testing.T) {
	soon, later := temporary("github.issues.delete", limitSoon, "delete"), temporary("github.issues.delete", limitLater, "delete")
	past := temporary("github.issues.delete", "2030-01-02T08:00:00Z", "delete")
	vorbild := vorbildScope(t.TempDir())
	vorbild.Paths, vorbild.TemporaryTools = nil, []TemporaryTool{later}
	child := vorbild
	child.Connection, child.Effects = "child", []string{"read"}
	child.Tools, child.Targets = []string{"github.issues.list"}, []string{"repos/o/a"}
	retarget := func(s *Scope) { s.Targets = []string{"repos/o/b"} }
	narrower := func(s *Scope) { s.Exclude = []string{"repos/o/a/x"} }
	tools := func(s *Scope) {
		s.Tools, s.Effects = []string{"github.issues.create", "github.issues.list"}, []string{"create", "read"}
	}

	for name, tc := range map[string]struct {
		create   bool
		old, new []TemporaryTool
		change   func(*Scope)
		covered  bool
	}{
		"new connection":       {create: true, new: []TemporaryTool{later}},
		"add":                  {new: []TemporaryTool{soon}},
		"add an expired one":   {new: []TemporaryTool{past}},
		"lengthen":             {old: []TemporaryTool{soon}, new: []TemporaryTool{later}},
		"make unreadable":      {old: []TemporaryTool{soon}, new: []TemporaryTool{temporary("github.issues.delete", "x", "delete")}},
		"another tool":         {old: []TemporaryTool{soon}, new: []TemporaryTool{temporary("github.issues.*", limitSoon, "delete")}},
		"a further effect":     {old: []TemporaryTool{soon}, new: []TemporaryTool{temporary("github.issues.delete", limitSoon, "delete", "update")}},
		"running, new target":  {old: []TemporaryTool{soon}, new: []TemporaryTool{soon}, change: retarget},
		"running, narrower":    {old: []TemporaryTool{soon}, new: []TemporaryTool{soon}, change: narrower, covered: true},
		"running, other tools": {old: []TemporaryTool{soon}, new: []TemporaryTool{soon}, change: tools, covered: true},
		"expired, new target":  {old: []TemporaryTool{past}, new: []TemporaryTool{past}, change: retarget, covered: true},
		"shorten":              {old: []TemporaryTool{later}, new: []TemporaryTool{soon}, covered: true},
		"drop":                 {old: []TemporaryTool{later}, covered: true},
	} {
		old, next := child, child
		old.TemporaryTools, next.TemporaryTools = tc.old, tc.new
		if tc.change != nil {
			tc.change(&next)
		}
		approved := &old
		if tc.create {
			approved = nil
		}
		change := temporaryChange(t, vorbild, approved, next)
		if change.Approved != tc.covered || slices.Contains(change.Gaps, GapTemporaryTools) == tc.covered {
			t.Errorf("%s: change = %+v, want covered %v", name, change, tc.covered)
		}
	}
}

// The temporary tools of a model release nothing for good.
func TestAModelsTemporaryToolIsNoPermanentOne(t *testing.T) {
	vorbild := vorbildScope(t.TempDir())
	vorbild.Paths = nil
	vorbild.TemporaryTools = []TemporaryTool{temporary("github.issues.update", limitLater, "update")}
	next := vorbild
	next.Connection, next.TemporaryTools = "child", nil
	next.Tools, next.Effects = []string{"github.issues.update"}, []string{"update"}
	if change := temporaryChange(t, vorbild, nil, next); change.Approved || !slices.Equal(change.Gaps, []string{GapEffects, GapTools}) {
		t.Errorf("change = %+v, want effects and tools open", change)
	}
}

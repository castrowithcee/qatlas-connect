package tui

import (
	"strings"
	"testing"
)

// answerPassphrase answers the passphrase dialog that must be open now.
func (w *requestWorld) answerPassphrase() {
	w.t.Helper()
	unlockWithAdminPassphrase(w.t, w.m, requestPassphrase)
	if w.m.adminSessionActive() {
		w.t.Fatal("an admin session time of 0 kept a session")
	}
}

// With an admin session time of 0 each decision takes one passphrase, and the next one asks again.
func TestRequestDecisionsWithoutAnAdminSession(t *testing.T) {
	for _, tt := range []struct {
		name, keys, status string
	}{
		{"accept", "y enter", "Accepted 1 tool(s) for listed"},
		{"decline", "x", "Declined 1 tool(s) for listed"},
		{"block", "b", "Blocked 1 tool(s) for listed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newRequestWorld(t, "unlocked")
			setAdminTimeout(t, w.m, "0s")
			w.ask("listed", "", "wiki.pages.delete")
			w.onRequest()
			pump(t, w.m, strings.Fields(tt.keys)...)
			w.answerPassphrase()
			if w.m.fail != "" || !strings.Contains(w.m.said(), tt.status) || len(w.openRequests()) != 0 {
				t.Fatalf("status %q, error %q, open %d, want %q", w.m.said(), w.m.fail, len(w.openRequests()), tt.status)
			}

			w.ask("reader", "", "wiki.pages.delete")
			w.onRequest()
			pump(t, w.m, "x")
			if w.m.screen != screenAdminAuth || len(w.openRequests()) != 1 {
				t.Errorf("screen %v, open %d, want the passphrase asked again", w.m.screen, len(w.openRequests()))
			}
		})
	}
}

func TestRequestCreateClosesWithoutAnAdminSession(t *testing.T) {
	w := newRequestWorld(t, "unlocked")
	setAdminTimeout(t, w.m, "0s")
	w.askCreate("wiki-admin", "", "wiki.pages.get")
	w.onRequest()
	w.walkRequestSetup("")
	press(t, w.m, "ctrl+s") // rights -> summary
	pump(t, w.m, "ctrl+s")  // save
	w.answerPassphrase()
	if _, ok := w.config().Connections["wiki-admin"]; !ok {
		t.Fatalf("the connection was not saved: status %q, error %q", w.m.said(), w.m.fail)
	}
	if len(w.openRequests()) != 0 || !strings.Contains(w.m.said(), "request accepted and closed") {
		t.Errorf("open %d, status %q, want the request closed", len(w.openRequests()), w.m.said())
	}
}

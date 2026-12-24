package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// approveVaulted approves every connection as it is configured now, the way a person did before the test.
func (w *requestWorld) approveVaulted() {
	w.t.Helper()
	v := vault.New(w.dir)
	_, err := v.Unlock(requestPassphrase)
	mustNoError(w.t, err)
	_, _, err = approval.Approve(context.Background(), w.config(), v, nil)
	mustNoError(w.t, err)
}

// widen changes a connection by hand, the way a program of the user could, and addForeign adds one that was
// never approved and has an address of its own.
func (w *requestWorld) widen(name string) {
	w.t.Helper()
	cfg := w.config()
	c := cfg.Connections[name]
	c.Effects = append(c.Effects, config.EffectUpdate)
	cfg.Connections[name] = c
	mustNoError(w.t, w.store.Save(cfg))
}

func (w *requestWorld) addForeign() {
	w.t.Helper()
	cfg := w.config()
	cfg.Services["other"] = config.Service{Provider: "wiki", BaseURL: "https://other.example.test"}
	cfg.Connections["foreign"] = config.Connection{Service: "other", Credential: "vcred", Effects: []config.Effect{config.EffectRead}}
	mustNoError(w.t, w.store.Save(cfg))
}

func (w *requestWorld) stillOpen(name string) bool {
	w.t.Helper()
	v := vault.New(w.dir)
	_, err := v.Unlock(requestPassphrase)
	mustNoError(w.t, err)
	report, err := approval.Pending(w.config(), v)
	mustNoError(w.t, err)
	_, open := manage.OpenChange(report, name)
	return open
}

// Accepting a request, to offer tools or to remove them, approves only a connection that was not open: the
// view says before what will happen, and a connection open already stays open.
func TestRequestAcceptApprovesOnlyAConnectionThatWasNotOpen(t *testing.T) {
	asks := []struct {
		name string
		ask  func(w *requestWorld, conn string)
	}{
		{"offer", func(w *requestWorld, conn string) { w.ask(conn, "", "wiki.pages.delete") }},
		{"remove", func(w *requestWorld, conn string) { w.askRemove(conn, "", "wiki.pages.get") }},
	}
	states := []struct {
		name, vault, conn, note, status string
		setup                           func(w *requestWorld)
		open                            bool
	}{
		{"closed", "unlocked", "vaulted", "The change is approved in the same step.", "connection approved",
			func(w *requestWorld) { w.approveVaulted() }, false},
		{"hand-widened", "unlocked", "vaulted", "already open", "was already open",
			func(w *requestWorld) { w.approveVaulted(); w.widen("vaulted") }, true},
		{"foreign", "unlocked", "foreign", "already open", "was already open",
			func(w *requestWorld) { w.approveVaulted(); w.addForeign() }, true},
		{"locked", "locked", "vaulted", "The vault is locked", "",
			func(w *requestWorld) { w.approveVaulted() }, false},
	}
	for _, a := range asks {
		for _, s := range states {
			t.Run(a.name+"/"+s.name, func(t *testing.T) {
				w := newRequestWorld(t, s.vault)
				s.setup(w)
				a.ask(w, s.conn)
				w.onRequest()
				press(t, w.m, "y")
				view := flatText(w.m.render())
				if !strings.Contains(view, s.note) {
					t.Errorf("the confirmation lacks %q:\n%s", s.note, view)
				}
				if s.name != "closed" && strings.Contains(view, "The change is approved in the same step.") {
					t.Errorf("the confirmation promises the approval:\n%s", view)
				}
				pump(t, w.m, "enter")
				if w.m.screen == screenAdminAuth {
					typeText(t, w.m, requestPassphrase)
					pump(t, w.m, "enter")
				}
				if w.m.fail != "" || !strings.Contains(w.m.said(), s.status) {
					t.Errorf("fail %q, status %q, want %q", w.m.fail, w.m.said(), s.status)
				}
				if s.name == "locked" {
					return
				}
				if got := w.stillOpen(s.conn); got != s.open {
					t.Errorf("connection open after accepting = %v, want %v", got, s.open)
				}
			})
		}
	}
}

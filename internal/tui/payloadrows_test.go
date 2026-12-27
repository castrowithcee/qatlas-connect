package tui

import (
	"maps"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// A payload field may be named like a fixed row of its form. Each value then still stays with its own row
// while rows are added and removed around it, and the form saves.
func TestPayloadFieldsNamedLikeRowsKeepTheirValues(t *testing.T) {
	h := newPayloadHarness(t, false)
	m := sizedModel(h.m, 110, 40)
	openSectionByName(t, m, sectionCredentials)
	pressNewPayload(t, m)
	typeText(t, m, "smtp")
	for _, name := range []string{"first", "name", "description", "id", "secrets"} {
		focusField(t, m, payloadNewLabel)
		typeText(t, m, name)
		pump(t, m, "enter")
		m.Update(tea.PasteMsg{Content: "canary-" + name})
	}
	focusField(t, m, "first")
	pump(t, m, "f8", "y")
	want := map[string]string{"name": "canary-name", "description": "canary-description", "id": "canary-id",
		"secrets": "canary-secrets"}
	got := map[string]string{}
	for _, at := range m.payloadRows() {
		got[m.fields[at].label] = m.fields[at].text
	}
	if !maps.Equal(got, want) {
		t.Fatalf("the rows hold %v, want %v", got, want)
	}
	pump(t, m, "ctrl+s")
	if cred, ok := m.cfg.Credentials["smtp"]; !ok || len(cred.Fields) != len(want) || cred.Description != "" {
		t.Errorf("saved %+v (screen %v, fail %q)", cred, m.screen, m.fail)
	}
}

// Text of a hand-written file reaches a row without the control characters the kit form refuses, and the form
// does not count that as a change of its own.
func TestStoredControlCharactersAreDroppedFromTextRows(t *testing.T) {
	if got := textField("description", "a\nb\tc\ad\u0085e", false).text; got != "a b cde" {
		t.Errorf("text %q", got)
	}
	m := sizedModel(groupModel(t), 140, 40)
	conn := m.cfg.Connections["wiki-docs"]
	conn.Description = "one\atwo"
	m.cfg.Connections["wiki-docs"] = conn
	m.cfg.Credentials["synthetic-payload"] = config.Credential{Type: config.CredentialTypeKeyring, Forward: true,
		Description: "one\ntwo", Fields: []string{"pin", "pin", "", "row 5", "a\ab"}}
	for sec, name := range map[section]string{sectionConnections: "wiki-docs", sectionCredentials: "synthetic-payload"} {
		openSectionByName(t, m, sec)
		m.openForm(name)
		pump(t, m, "tab")
		if reason := kitRefusal(m); reason != "" {
			t.Errorf("%s: %s", name, reason)
		}
		pump(t, m, "esc")
		if m.screen == screenLeave {
			t.Errorf("%s: an untouched form asks about changes", name)
		}
	}
}

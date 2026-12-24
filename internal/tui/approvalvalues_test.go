package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

func approvalValueModel(t *testing.T, width int) *Model {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qconnect")
	store, _, _ := newApprovalFixture(t, dir, "correct horse battery staple")
	m := openApprovalModel(t, store, dir)
	m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
	return m
}

// drawnBody is the body of the detail screen of change as drawn, without styles.
func drawnBody(m *Model, change approval.Change) []string {
	lines := m.approvalBody(change)
	for i := range lines {
		lines[i] = strings.TrimRight(ansi.Strip(lines[i]), " ")
	}
	return lines
}

func TestApprovalShowsAndCopiesEveryEntryOfALongList(t *testing.T) {
	const passphrase = "correct horse battery staple"
	dir := filepath.Join(t.TempDir(), "qconnect")
	reg := capability.NewRegistry()
	mustNoError(t, reg.RegisterProvider(config.ProviderMetadata{
		ID: "bookstack", Name: "BookStack",
		SecretRoles: []config.SecretRole{{Name: "token-id", Description: "id"}},
		Target:      config.TargetMetadata{Label: "target", Multiple: true},
	}, nil))
	var targets []string
	for i := range 300 {
		targets = append(targets, fmt.Sprintf("book-%03d", i))
	}
	store := config.NewStore(filepath.Join(dir, "config.yaml"), reg)
	cfg := store.New()
	mustNoError(t, cfg.SetService("wiki", config.Service{
		Provider: "bookstack", BaseURL: "https://wiki.example.invalid",
	}))
	mustNoError(t, cfg.SetCredential("reader", config.Credential{
		Provider: "bookstack", Type: config.CredentialTypeVault,
	}))
	mustNoError(t, cfg.SetConnection("personal", config.Connection{
		Service: "wiki", Credential: "reader", Effects: []config.Effect{config.EffectRead}, Targets: targets,
	}))
	mustNoError(t, store.Save(cfg))
	setup, _ := newVaultResolver(t, dir)
	mustNoError(t, setup.SetVault("reader", "token-id", "canary-token-id-71ac",
		func(string) (string, error) { return passphrase, nil }))
	m := openApprovalDetail(t, dir, passphrase, store)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	seen := false
	for range 100 {
		seen = seen || strings.Contains(screenOf(m), "book-299")
		press(t, m, "pgdown")
	}
	if !seen {
		t.Error("scrolling never reaches the last target")
	}
	copied := m.copyClean(m.copySource()())
	for _, want := range targets {
		if !strings.Contains(copied, want+"\n") && !strings.HasSuffix(copied, want) {
			t.Fatalf("the copy lacks %s", want)
		}
	}
}

func TestApprovalWrapsALongEntryWhole(t *testing.T) {
	m := approvalValueModel(t, 40)
	// A wrapped part that starts like an entry must still stand apart from the entries.
	long := strings.Repeat("abcde+ -fg", 40)
	change := approval.Change{New: true, After: vault.Scope{Targets: []string{long, "last"}}}
	lines := drawnBody(m, change)

	first := -1
	for i, line := range lines {
		if strings.Contains(line, "abcde") {
			first = i
			break
		}
	}
	if first < 0 {
		t.Fatalf("no entry:\n%s", strings.Join(lines, "\n"))
	}
	column := len(lines[first]) - len(strings.TrimLeft(lines[first], " "))
	got := strings.TrimLeft(lines[first], " ")
	for _, line := range lines[first+1:] {
		if strings.TrimSpace(line) == "last" {
			break
		}
		if !strings.HasPrefix(line, strings.Repeat(" ", column+2)) {
			t.Fatalf("a continuation reads as an entry: %q", line)
		}
		got += line[column+2:]
	}
	// Spaces at the edge of a wrapped part are not drawn apart from the indent.
	if strings.ReplaceAll(got, " ", "") != strings.ReplaceAll(long, " ", "") {
		t.Errorf("the entry is not whole:\n%s", strings.Join(lines, "\n"))
	}
	for _, line := range lines {
		if len([]rune(line)) > 40 {
			t.Errorf("line wider than the screen: %q", line)
		}
	}
}

func TestApprovalReplacesControlAndFormatCharacters(t *testing.T) {
	m := approvalValueModel(t, 80)
	bad := strings.Repeat("a", 300) + "\n+ b\u202ec\x1b[2Jd\u200be"
	change := approval.Change{New: true, After: vault.Scope{Targets: []string{bad, "z"}}}
	text := strings.Join(factsText(m.approvalFacts(change)), "\n")
	if !strings.Contains(text, "a�+ b�c�[2Jd�e") || strings.ContainsAny(text, "\u202e\u200b\x1b") {
		t.Errorf("characters are not replaced or the value is cut:\n%s", text)
	}
}

func TestApprovalListsBothSidesOfAModeSwitch(t *testing.T) {
	change := approval.Change{
		After:  vault.Scope{Paths: []string{"/one", "/two"}},
		Fields: []approval.FieldChange{{Field: approval.FieldPaths, Before: "(every project)", After: "/one /two"}},
	}
	rows := approvalDetailRows(change)
	got := strings.Join(rows, "\n")
	for _, want := range []string{"(every project) -> 2 entries", "+ /one\n+ /two"} {
		if !strings.Contains(got, want) {
			t.Errorf("rows lack %q:\n%s", want, got)
		}
	}
}

func TestApproveAllDoesNotCutTheCertificateLine(t *testing.T) {
	const passphrase = "correct horse battery staple"
	dir := filepath.Join(t.TempDir(), "qconnect")
	store, cfg, _ := newApprovalFixture(t, dir, passphrase)
	host := "https://wiki.example.invalid/" + strings.Repeat("a", 300)
	mustNoError(t, cfg.SetService("wiki", config.Service{
		Provider: "bookstack", BaseURL: host, CACertificates: devicePEM(t, "my-ca"),
	}))
	mustNoError(t, store.Save(cfg))
	m := openApprovalDetail(t, dir, passphrase, store)
	m.openApproveAll()
	details := m.approveAllAsk().details
	if len(details) != 2 {
		t.Fatalf("details = %+v, want the address and the certificate", details)
	}
	for _, line := range details {
		if !strings.Contains(line.Text, host) || line.Prefix == "" {
			t.Errorf("line = %+v, want the whole line behind a mark", line)
		}
	}
}

// approvalDetailRows is the detail screen's text with unchanged entries folded away: see approvalBody.
func approvalDetailRows(c approval.Change) []string {
	rows := approvalBody(c, false, func(entry string) string { return entry })
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.text
	}
	return out
}

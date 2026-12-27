package tui

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// keepUnlockedModel is a form of an unlocked vault with the setting off, and the path its machine key takes.
func keepUnlockedModel(t *testing.T) (*Model, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	m, _ := unlockedSettingsModel(t)
	openVaultSection(t, m)
	keyPath, err := vault.MachineKeyPath(m.secrets.Vault().Dir())
	mustNoError(t, err)
	return m, keyPath
}

// Turning on "keep unlocked" writes nothing until the warning is answered yes; no leaves the form and the vault
// as they were.
func TestKeepUnlockedRowAsksWithTheWarningBeforeItWrites(t *testing.T) {
	m, keyPath := keepUnlockedModel(t)
	if f := m.field(keepUnlockedLabel); f == nil || f.readOnly || f.value() != keepUnlockedOff {
		t.Fatalf("row %q = %+v, want an editable row that is off", keepUnlockedLabel, f)
	}

	focusRole(t, m, keepUnlockedLabel)
	stepChoice(t, m, 1)
	press(t, m, "ctrl+s")
	if m.screen != screenConfirm || m.keepConfirm == nil {
		t.Fatalf("screen %v, keepConfirm %v after saving, want the question", m.screen, m.keepConfirm)
	}
	q, _ := m.currentAsk()
	if !strings.Contains(q.consequence, "every program of this user can open the vault") ||
		!strings.Contains(q.consequence, "copies the whole disk") {
		t.Fatalf("the question warns %q, want both exposures", q.consequence)
	}
	if got, _ := m.secrets.Vault().Settings(); got.KeepUnlocked {
		t.Fatal("the setting was written before the answer")
	}
	press(t, m, "n")
	if m.screen != screenForm || m.keepConfirm != nil {
		t.Fatalf("screen %v, keepConfirm %v after no, want the form", m.screen, m.keepConfirm)
	}
	if _, err := os.Stat(keyPath); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("no wrote a machine key: %v", err)
	}
}

// Yes to the warning turns the setting on and makes the machine key, and the header then shows that the vault
// stays unlocked in place of a deadline.
func TestKeepUnlockedYesTurnsItOnAndTheHeaderSaysSo(t *testing.T) {
	m, keyPath := keepUnlockedModel(t)
	focusRole(t, m, keepUnlockedLabel)
	stepChoice(t, m, 1)
	press(t, m, "ctrl+s")
	press(t, m, "y")
	if m.fail != "" || m.screen != screenForm {
		t.Fatalf("yes: fail %q, screen %v", m.fail, m.screen)
	}
	if got, _ := m.secrets.Vault().Settings(); !got.KeepUnlocked {
		t.Fatal("yes did not turn the setting on")
	}
	if _, err := os.Stat(keyPath); err != nil {
		t.Fatalf("no machine key after yes: %v", err)
	}
	if got := m.vaultHeaderText(); !strings.Contains(got, "vault stays unlocked") || strings.Contains(got, "until") {
		t.Fatalf("header %q, want the vault staying unlocked and no deadline", got)
	}
}

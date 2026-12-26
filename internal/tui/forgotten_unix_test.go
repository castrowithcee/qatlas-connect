//go:build linux || darwin

package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// A running vault process is locked before the new passphrase is written, whatever the key turns out to be, and the end
// tells so, also after a wrong key the person gave up on.
func TestTheResetTellsThatItLockedTheVaultProcess(t *testing.T) {
	for _, right := range []bool{true, false} {
		dir := filepath.Join(t.TempDir(), "qconnect")
		m, _ := newEncryptedVaultModel(t, dir, forgottenOld, false)
		key, err := vault.New(dir).NewRecoveryKey(forgottenOld)
		mustNoError(t, err)
		_, client := serveVaultProcess(t, dir, forgottenOld)
		openVaultSection(t, m)
		focusRole(t, m, "change passphrase")
		pump(t, m, "enter", "tab")
		if right {
			enterText(t, m, key, forgottenNew, forgottenNew)
		} else {
			enterText(t, m, "wrong", forgottenNew, forgottenNew)
			pump(t, m, "esc")
		}
		if _, err := client.Status(context.Background()); err == nil {
			t.Error("the vault process still holds the vault open")
		}
		if m.reset == nil || !strings.Contains(glued(screenText(m)), glued("the vault process was locked")) {
			t.Errorf("right key %v: the lock is not told:\n%s", right, ansi.Strip(m.render()))
		}
		if passphraseOpens(dir, forgottenOld) == right {
			t.Errorf("right key %v: the old passphrase opens the vault: %v", right, !right)
		}
		end, at := resetLeft, screenVaultOffer
		if right {
			end, at = resetDone, screenForm
		}
		closeResetEnd(t, m, end)
		if m.screen != at {
			t.Errorf("right key %v: screen %v, want %v", right, m.screen, at)
		}
	}
}

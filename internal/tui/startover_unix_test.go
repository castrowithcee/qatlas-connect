//go:build linux || darwin

package tui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// Starting over ends the vault process of the old vault. Another window that had that vault open with an admin session
// forgets both on its next look.
func TestStartOverEndsWhatHeldTheOldVaultOpen(t *testing.T) {
	m, dir := lostModel(t, false)
	other := openApprovalModel(t, newTestStore(t, dir+"/config.yaml"), dir)
	_, client := serveVaultProcess(t, dir, forgottenOld)
	press(t, other, "ctrl+l")
	enterText(t, other, forgottenOld)
	pumpTick(other)
	if !other.adminSessionActive() || other.vaultSeenPID == 0 {
		t.Fatal("the other window holds no session or saw no vault process")
	}

	press(t, m, "ctrl+l")
	if m.screen != screenVaultUnlock {
		t.Fatalf("screen %v, want the prompt", m.screen)
	}
	pump(t, m, "tab", "y")
	enterText(t, m, forgottenNew, forgottenNew)
	wantStep(t, m, startOverDone)
	if _, err := client.Status(context.Background()); err == nil {
		t.Error("the vault process still holds the old vault open")
	}

	pumpTick(other)
	if other.adminSessionActive() || other.vaultState() != vault.StateLocked {
		t.Error("the other window still has its session or the old vault open")
	}
	ran := false
	other.requireAdmin(func(manage.AdminProof) tea.Cmd { ran = true; return nil })
	if ran || other.screen != screenAdminAuth {
		t.Error("a change in the other window does not ask for the new passphrase")
	}
}

// Whatever stores a first secret finishes an interrupted start over first: the person is told of the copies and the
// folder, the secret is stored as it was entered, and the new vault goes to a vault process. Declined, no vault is made.
func TestEveryFirstSecretFinishesAnInterruptedStartOver(t *testing.T) {
	for name, route := range firstSecretRoutes {
		t.Run(name, func(t *testing.T) {
			withStartableVaultProcess(t)
			dir := filepath.Join(t.TempDir(), "qconnect")
			mustNoError(t, vault.New(dir).Encrypt(forgottenOld))
			moveInto(t, dir, "recipient", "secrets.age", "key.age")
			copied := plainCopyIn(t, dir)

			declined := route(t, dir)
			wantStep(t, declined, startOverAsk)
			pump(t, declined, "n")
			if declined.screen == screenVaultOffer || declined.vaultOffer != nil || vaultStateIn(t, dir) != vault.StateAbsent {
				t.Fatalf("declined: screen %v, vault %v", declined.screen, vaultStateIn(t, dir))
			}
			back := declined.screen
			mustNoError(t, os.Remove(filepath.Join(dir, "config.yaml")))

			m := route(t, dir)
			pump(t, m, "y")
			enterText(t, m, firstSecretPassphrase, firstSecretPassphrase)
			wantStep(t, m, startOverDone)
			wantShown(t, m, copied, vault.New(dir).EarlierVaults()[0])
			goOn(t, m)
			goOn(t, m)
			if m.recovery == nil || m.beneathVaultPrompt() != m.screen || m.screen != back {
				t.Errorf("the recovery key stands over screen %v, want %v", m.screen, back)
			}
			keepRecoveryKey(t, m)
			assertFirstSecretStored(t, m, dir)
		})
	}
}

func assertFirstSecretStored(t *testing.T, m *Model, dir string) {
	t.Helper()
	if m.fail != "" || m.vaultBusy || m.busy != "" || m.newVault != "" {
		t.Errorf("after the save: error %q, busy %v %q", m.fail, m.vaultBusy, m.busy)
	}
	v := unlockedVault(t, dir)
	reader, err := v.HasEntry("reader")
	mustNoError(t, err)
	billing, err := v.HasEntry("billing")
	mustNoError(t, err)
	if !reader && !billing {
		t.Error("the vault does not hold the first secret")
	}
	client, err := vaultproc.ProcessClientOf(vault.New(dir))
	mustNoError(t, err)
	if status, err := client.Status(context.Background()); err != nil || m.vaultSeenPID != status.PID {
		t.Errorf("Status() = %v, want the vault open for calls and followed by the window", err)
	}
}

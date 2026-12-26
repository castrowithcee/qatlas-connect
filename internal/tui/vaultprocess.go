// The hand-off of an unlocked vault to a vault process and the lock that ends it, split from the vault
// header (vaultheader.go) without a change of behaviour.
package tui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// vaultProcessStartedMsg carries the outcome of handing the vault to a vault process back into the event
// loop; see startVaultProcess.
type vaultProcessStartedMsg struct {
	err error
	// pid is the vault process that holds the vault after the hand-off, 0 if none does.
	pid int
	// ended is the id of a vault process with a replaced program that was ended first, 0 if none was.
	ended int
	// rekeyed is the id of a vault process locked first because it held the key from before the vault moved
	// to a post-quantum key, 0 if none was.
	rekeyed int
}

// startVaultProcessFn is what startVaultProcess calls to actually hand the vault to a new vault process
// once none answers yet: vaultproc.StartProcess for a real run, which starts a second copy of the running
// program. A test replaces it with one that starts an in-process vaultproc.Server instead, the same way
// package cli keeps 'vault unlock' itself from starting a second copy of its own test binary (see
// runAsQatlasEnv there); everything around this seam, checking whether a process already answers and
// building the snapshot, still runs for real.
var startVaultProcessFn = vaultproc.StartProcess

// startVaultProcess hands the just-unlocked vault to a vault process on Linux, macOS, and Windows, exactly the way 'qconnect
// vault unlock' does (see vaultproc.StartProcess, the shared core both run): nil where this platform
// runs no vault process at all, so the caller never has to ask vaultproc.Supported itself. A process already
// running elsewhere, or none running yet because this platform never starts one, stays silent; any other
// failure becomes a warning with secret.VaultProcessRemedy, never with a secret value, the same rule
// manage.Service.LockVaultProcess already follows.
func (m *Model) startVaultProcess() tea.Cmd {
	if !vaultproc.Supported {
		return nil
	}
	v := m.secrets.Vault()
	if v == nil {
		return nil
	}
	configPath, err := filepath.Abs(m.svc.Path())
	if err != nil {
		return func() tea.Msg { return vaultProcessStartedMsg{err: err} }
	}
	m.busy = tr(tBusyVaultProcess)
	return func() tea.Msg {
		ended := 0
		client, err := vaultproc.ProcessClientOf(v)
		if err != nil {
			return vaultProcessStartedMsg{err: err}
		}
		// A process holding the key from before this unlock moved the vault is locked, so a new one starts.
		rekeyed, err := vaultproc.EndEarlierKey(context.Background(), v)
		if err != nil {
			return vaultProcessStartedMsg{err: err}
		}
		if status, err := client.Status(context.Background()); err == nil {
			// Another window, or another terminal's 'qconnect vault unlock', already started one: nothing more
			// to do.
			return vaultProcessStartedMsg{pid: status.PID}
		} else if errors.Is(err, vaultproc.ErrReplaced) {
			// Its program was replaced and no successor took over: it is ended, as 'qconnect vault lock'
			// does, and a new one started with the vault unlocked here.
			pid, endErr := vaultproc.EndReplaced(context.Background(), client)
			if endErr != nil {
				return vaultProcessStartedMsg{err: endErr}
			}
			ended = pid
		} else if !errors.Is(err, vaultproc.ErrNotRunning) {
			return vaultProcessStartedMsg{err: err}
		}
		snap, err := v.Snapshot()
		if err != nil {
			return vaultProcessStartedMsg{err: err, ended: ended}
		}
		status, err := startVaultProcessFn(context.Background(), configPath, snap, client)
		return vaultProcessStartedMsg{err: err, pid: status.PID, ended: ended, rekeyed: rekeyed}
	}
}

// handOverVault starts this window's hold on the key it just unlocked or made and hands the vault to a vault
// process; the vault counts as busy until handleVaultProcessStarted.
func (m *Model) handOverVault() tea.Cmd {
	m.vaultProcessUnlocked, m.vaultProcessEndsAt, m.vaultKeptByProcess = false, time.Time{}, false
	m.beginWindowKey()
	cmd := m.startVaultProcess()
	m.vaultBusy = cmd != nil
	if cmd == nil {
		m.busy = ""
	}
	return cmd
}

// openNewVaultOffer asks for the passphrase of the vault that the write resume starts creates with its first
// secret. The outcome of that write hands the vault over (see handOverNewVault). Where starting over was cut short,
// it asks to finish that instead, which tells what became of the earlier vault, and only then goes on with resume.
func (m *Model) openNewVaultOffer(resume func(offer func(string) (string, error)) tea.Cmd, cancel func() tea.Cmd) {
	interrupted := m.startOverInterrupted()
	if interrupted && m.startOverBlocked() {
		cancel()
		m.say(tr(tVaultWriteBusy))
		return
	}
	first := manage.BeforeFirstSecret(m.secrets.Vault())
	m.openVaultOfferFor(tVaultOfferTitle, vaultFirstSecretHint(), true,
		func(offer func(string) (string, error)) tea.Cmd {
			cmd := resume(offer)
			if cmd != nil {
				m.newVault, _ = offer("")
				m.firstSecret = first
			}
			return cmd
		}, cancel)
	if interrupted {
		m.openStartOver()
	}
}

// handOverNewVault adds the recovery key and the hand-off of a vault that a first secret just created to cmd,
// what the outcome of a write runs next. It waits for a save or vault work still in flight, such as the approval
// after the save. A write that failed after creating the vault gets both too; one that failed before leaves
// nothing to do.
func (m *Model) handOverNewVault(cmd tea.Cmd) tea.Cmd {
	if m.newVault == "" || m.vaultBusy || m.wizard != nil && m.wizard.saving {
		return cmd
	}
	passphrase := m.newVault
	m.newVault = ""
	switch made, needsKey := m.firstSecret.Made(); {
	case !made:
		return cmd
	case !needsKey:
		return tea.Batch(cmd, m.handOverVault())
	}
	return tea.Batch(cmd, m.makeRecoveryKey(passphrase, m.handOverVault, nil))
}

// handleVaultProcessStarted reports a failed hand-off as a warning, never blocking anything the unlock
// itself already finished: the vault stays unlocked in this process either way. The process it handed to is
// the first one this window has seen since its unlock; an answer asked during the hand-off is dropped.
func (m *Model) handleVaultProcessStarted(msg vaultProcessStartedMsg) tea.Cmd {
	m.vaultBusy, m.busy = false, ""
	m.vaultKeyGen++
	m.vaultSeenPID = m.windowKey(m.vaultPlace()).Seen(vaultproc.Status{PID: msg.pid}, msg.err).SeenPID
	ended := processEndedTexts(msg)
	if msg.err == nil {
		if len(ended) > 0 {
			m.say(strings.Join(ended, "; "))
		}
		return nil
	}
	warning := tr(tVaultProcessNotStarted, m.redactor.Apply(msg.err.Error()), secret.VaultProcessRemedy(msg.err))
	m.addWarning(strings.Join(append(ended, warning), "; "))
	return nil
}

// openVaultLockConfirm opens the short confirmation 'ctrl+l' asks before locking an unlocked, encrypted
// vault (see handleVaultLockKey); back is the screen it returns to either way.
func (m *Model) openVaultLockConfirm(back screen) {
	m.vaultLockConfirm, m.vaultLockBack = true, back
	m.screen = screenConfirm
	m.clearMessages()
}

// vaultLockAsk is the "Lock the vault now?" question.
func (m *Model) vaultLockAsk() ask {
	return ask{
		title:       tAskLock,
		question:    tr(tLockTitle),
		consequence: tr(tLockConsequence),
		answers:     yesNo("{yes} lock", "{no}/{back} stay unlocked"),
		keep:        actNo,
	}
}

// vaultLockedMsg carries the outcome of locking the vault back into the event loop.
type vaultLockedMsg struct {
	err error
}

// beginVaultLock runs the three things 'ctrl+l' answered "y" does: locks the vault process that
// holds it unlocked outside this run, the same way 'qconnect vault lock' does (see vaultproc.LockProcess,
// the shared core both run); forgets the key and document this process itself holds, the closest the vault
// API comes to undoing Unlock (see vault.Vault.Forget); and, once the command returns, ends this window's
// admin session (see handleVaultLocked), since managing without an unlocked vault is not possible anyway.
// Both vault actions run as a command: locking a running process is a socket round trip, never the event
// loop's job.
func (m *Model) beginVaultLock() tea.Cmd {
	v := m.secrets.Vault()
	if v == nil {
		return nil
	}
	m.vaultBusy = true
	m.busy = tr(tBusyLocking)
	return func() tea.Msg {
		// The machine key goes first, so no call opens the vault again once its vault process is locked.
		keyErr := v.RemoveMachineKey()
		_, err := vaultproc.LockProcess(context.Background(), v)
		v.Forget()
		return vaultLockedMsg{err: errors.Join(err, keyErr)}
	}
}

// handleVaultLocked applies the outcome of beginVaultLock. The key is forgotten and the admin session ended
// either way: both are this window's own state, and neither depends on whether a remote vault process could
// be reached to lock as well.
func (m *Model) handleVaultLocked(msg vaultLockedMsg) tea.Cmd {
	m.vaultBusy, m.busy = false, ""
	m.endWindowKey()
	m.endAdminSession()
	m.RefreshAdminTimeout()
	processOnly := m.vaultProcessOnly()
	m.vaultProcessUnlocked, m.vaultProcessEndsAt, m.vaultKeptByProcess = false, time.Time{}, false
	if processOnly {
		m.rebuildVaultRows()
	}
	if msg.err != nil {
		m.fail = tr(tVaultProcessNotLocked, m.redactor.Apply(msg.err.Error()), secret.VaultProcessRemedy(msg.err))
		return nil
	}
	m.done(tr(tVaultNowLocked))
	return nil
}

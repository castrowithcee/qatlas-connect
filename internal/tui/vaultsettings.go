package tui

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// Vault actions: what an action row of the vault form runs on enter or a click.
const (
	vaultActionEncrypt    = "encrypt"
	vaultActionPassphrase = "passphrase"
)

// shownSettings are the vault settings a form opened with; the alias keeps the vault package out of the
// files that only hold the model.
type shownSettings = vault.Settings

const (
	updateBehaviourLabel = "update behaviour"
	idleTimeoutLabel     = "idle timeout"
	maxUnlockLabel       = "max unlock time"
	adminTimeoutLabel    = "admin timeout"
	logRetentionLabel    = "log retention"
)

// vaultActionDone is the status line once an action finished without error.
func vaultActionDone(action string) string {
	switch action {
	case vaultActionEncrypt:
		return tr(tVaultDoneEncrypt)
	case vaultActionPassphrase:
		return tr(tVaultDonePassphrase)
	case vaultActionCreate:
		return tr(tVaultDoneCreate)
	case vaultActionRemoveKey:
		return tr(tRecoveryRemoved)
	}
	return ""
}

// vaultActionMsg carries the outcome of Encrypt or ChangePassphrase back into the event loop.
// procNote is set only for ChangePassphrase, which locks a running vault process first (see
// manage.Service.LockVaultProcess): what that found, in the editor's own short words, "" when there was nothing to
// lock.
type vaultActionMsg struct {
	action   string
	proof    manage.AdminProof
	err      error
	procNote string
	// passphrase is the first one the vault just got, which makes its recovery key; empty where it had one.
	passphrase string
	// next runs after the action succeeded and the recovery key was shown, nil for nothing.
	next func() tea.Cmd
}

// openVaultForm opens the vault section: a settings form without a list, over the vault's own state, built
// fresh every time so it never shows anything but what the vault and the configuration hold right now. It
// never clears status or fail itself, so a caller that just set one to report what it did is not undone by
// the rebuild; showList clears them before opening the section fresh from the tab line or a list.
func (m *Model) openVaultForm() tea.Cmd {
	m.editing = ""
	m.screen = screenForm
	m.fields = m.vaultFields()
	m.focus = m.firstEditable()
	m.keepPristine()
	return nil
}

// rebuildVaultRows rebuilds the read-only rows of an open Vault page after the vault process started or ended.
// Rows that were editable stay, so nothing typed is lost.
func (m *Model) rebuildVaultRows() {
	if m.section != sectionVault || m.settingsShown != nil || len(m.fields) == 0 || m.fields[0].kind != fieldVaultState ||
		m.vaultState() != vault.StateLocked {
		return
	}
	m.fields = m.vaultFields()
	m.focus = m.firstEditable()
	m.keepPristine()
}

// vaultFields builds the rows of the vault form: the state, the actions that apply to it, and the vault
// settings, which are stored in the vault itself and so are editable only while this run holds it unlocked.
func (m *Model) vaultFields() []field {
	fields := []field{{label: "state", kind: fieldVaultState, readOnly: true}}

	if m.vaultProcessOnly() {
		fields = append(fields, vaultActionField(vaultActionWindowKey, windowKeyLabel, tr(tVaultWindowKeyHint), tr(tVaultWindowKeyDetail)))
	}

	switch m.vaultState() {
	case vault.StateUnencrypted:
		fields = append(fields, vaultActionField(vaultActionEncrypt, "encrypt", tr(tVaultEncryptHint), tr(tVaultEncryptDetail)))
	case vault.StateLocked, vault.StateUnlocked:
		fields = append(fields,
			vaultActionField(vaultActionPassphrase, "change passphrase", tr(tVaultPassphraseHint), tr(tVaultPassphraseDetail)))
		fields = append(fields, m.recoveryKeyFields()...)
	}
	if m.canStartOver() {
		fields = append(fields, vaultActionField(vaultActionStartOver, startOverLabel, tr(tStartOverHint), tr(tStartOverDetail)))
	}

	if len(m.legacyEntries()) > 0 {
		fields = append(fields, vaultActionField(vaultActionMigrate, "migrate credentials.yaml", tr(tVaultMigrateHint), tr(tVaultMigrateDetail)))
	}

	return append(fields, m.vaultSettingFields()...)
}

// vaultSettingFields are the rows of the settings stored authenticated in the encrypted vault's settings.age,
// never in config.yaml: the update behaviour, the idle timeout, the maximum unlock time, the admin session
// timeout, and the log retention. They are editable only while this run holds the vault unlocked, the only time the stored values
// can be read and a change written; otherwise they are read-only rows that name why. An untrusted settings.age
// shows the safe values with a warning, and saving replaces it.
func (m *Model) vaultSettingFields() []field {
	m.settingsShown = nil
	reason := ""
	switch m.vaultState() {
	case vault.StateUnlocked:
		settings, err := m.secrets.Vault().Settings()
		untrusted := errors.Is(err, vault.ErrSettingsUntrusted)
		if err != nil && !untrusted {
			reason = m.redactor.Apply(err.Error())
			break
		}
		m.settingsShown = &settings
		behaviour := choiceField(updateBehaviourLabel, []string{string(vault.UpdateHandover), string(vault.UpdateLock)},
			string(settings.Update)).withHint(tr(tUpdateBehaviourHint)).withDetail(tr(tUpdateBehaviourDetail))
		idle := textField(idleTimeoutLabel, vault.FormatTimeout(settings.IdleTimeout), false).
			withHint(tr(tVaultIdleHint)).withDetail(tr(tVaultIdleDetail))
		maxUnlock := textField(maxUnlockLabel, vault.FormatTimeout(settings.MaxUnlock), false).
			withHint(tr(tVaultMaxUnlockHint)).withDetail(tr(tVaultMaxUnlockDetail))
		admin := textField(adminTimeoutLabel, vault.FormatTimeout(settings.AdminTimeout), false).
			withHint(tr(tVaultAdminHint)).withDetail(tr(tVaultAdminDetail))
		retention := textField(logRetentionLabel, strconv.Itoa(settings.RetentionDays), false).
			withHint(tr(tVaultRetentionHint)).withDetail(tr(tVaultRetentionDetail))
		keep := keepUnlockedField(settings.KeepUnlocked)
		rows := append([]field{behaviour, idle, maxUnlock, admin, retention, keep}, proxyFields(settings)...)
		if untrusted {
			for i := range rows {
				rows[i].hint = tr(tVaultSettingsUntrustedHint)
				rows[i].detail = tr(tVaultSettingsUntrustedDetail, rows[i].detail)
			}
		}
		return rows
	case vault.StateLocked:
		reason = tr(tVaultLockedUnlockKey)
		if m.vaultProcessOnly() {
			reason = tr(tVaultSettingsProcessOnly)
		}
	default:
		reason = tr(tVaultNeedsPassphrase)
	}
	rows := make([]field, 0, 9)
	for _, label := range append([]string{updateBehaviourLabel, idleTimeoutLabel, maxUnlockLabel, adminTimeoutLabel,
		logRetentionLabel, keepUnlockedLabel}, proxyLabels()...) {
		rows = append(rows, textField(label, "", true).withHint(reason))
	}
	return rows
}

// vaultActionField is one action row of the vault form: it runs at once on enter, never deferred to ctrl+s.
func vaultActionField(action, label, hint, detail string) field {
	return field{label: label, kind: fieldVaultAction, action: action, hint: hint, detail: detail}
}

// ownVault is the state of the vault as this process alone finds it, whatever a vault process holds.
type ownVault struct {
	configured bool
	state      vault.State
	err        error
}

func (m *Model) readOwnVault() ownVault {
	v := m.secrets.Vault()
	if v == nil {
		return ownVault{}
	}
	state, err := v.State()
	return ownVault{configured: true, state: state, err: err}
}

// vaultState is the vault's current state, StateAbsent when this run has no vault configured at all or
// reading it failed; either way there is nothing more specific to act on.
func (m *Model) vaultState() vault.State {
	own := m.vaultRead().own()
	if !own.configured || own.err != nil {
		return vault.StateAbsent
	}
	return own.state
}

// vaultStateText is what the state row of the vault form shows.
func (m *Model) vaultStateText() string {
	own := m.vaultRead().own()
	if !own.configured {
		return tr(tVaultNone)
	}
	if own.err != nil {
		return m.redactor.Apply(own.err.Error())
	}
	switch own.state {
	case vault.StateAbsent:
		return tr(tVaultStateNone)
	case vault.StateUnencrypted:
		return tr(tVaultStateUnencrypted)
	case vault.StateLocked:
		if m.vaultProcessOnly() {
			return tr(tVaultStateProcessOnly)
		}
		return tr(tVaultStateLocked)
	case vault.StateUnlocked:
		return tr(tVaultStateUnlocked)
	}
	return string(own.state)
}

// vaultStateWarning names the one state worth a person's attention, in the same words 'qconnect vault status'
// uses, so the two never drift apart.
func (m *Model) vaultStateWarning() string {
	if m.vaultState() != vault.StateUnencrypted {
		return ""
	}
	return tr(tVaultStateWarning)
}

// saveVault writes the vault settings of the form into settings.age with one write, the only rows ctrl+s
// saves on this form, and never touches config.yaml; every action row already ran on its own enter (see
// runVaultActionField). Both callers reach it through requireAdmin, so it runs only inside a proven admin
// session. Nothing is written for a value that does not parse or validate, or when nothing differs.
func (m *Model) saveVault(proof manage.AdminProof) tea.Cmd {
	shown := m.settingsShown
	if shown == nil {
		return nil
	}
	next := *shown
	next.Update = vault.UpdateBehaviour(m.fieldValue(updateBehaviourLabel))
	var err error
	if next.IdleTimeout, err = time.ParseDuration(strings.TrimSpace(m.fieldValue(idleTimeoutLabel))); err != nil {
		m.fail = tr(tVaultSettingBadDuration, labelText(idleTimeoutLabel))
		return nil
	}
	if next.MaxUnlock, err = time.ParseDuration(strings.TrimSpace(m.fieldValue(maxUnlockLabel))); err != nil {
		m.fail = tr(tVaultSettingBadDuration, labelText(maxUnlockLabel))
		return nil
	}
	if next.AdminTimeout, err = time.ParseDuration(strings.TrimSpace(m.fieldValue(adminTimeoutLabel))); err != nil {
		m.fail = tr(tVaultSettingBadDuration, labelText(adminTimeoutLabel))
		return nil
	}
	if next.RetentionDays, err = strconv.Atoi(strings.TrimSpace(m.fieldValue(logRetentionLabel))); err != nil {
		m.fail = tr(tVaultSettingBadNumber, labelText(logRetentionLabel))
		return nil
	}
	next.KeepUnlocked = m.fieldValue(keepUnlockedLabel) == keepUnlockedOn
	m.readProxyFields(*shown, &next)
	if next == *shown {
		return nil
	}
	if err := next.Validate(); err != nil {
		m.fail = m.redactor.Apply(err.Error())
		return nil
	}
	if next.KeepUnlocked && !shown.KeepUnlocked {
		return m.askKeepUnlocked(proof, next)
	}
	return m.writeVaultSettings(proof, next)
}

// writeVaultSettings writes what next changes in the settings shown to settings.age and rebuilds the form from what the vault holds now.
func (m *Model) writeVaultSettings(proof manage.AdminProof, next shownSettings) tea.Cmd {
	shown := m.settingsShown
	if m.secrets.Vault() == nil || shown == nil {
		m.fail = tr(tVaultNone)
		return nil
	}
	// A vault no longer kept unlocked has its vault process locked, which is a quick local round trip.
	note, err := m.svc.SetVaultSettings(context.Background(), proof, m.secrets.Vault(), *shown, next, "", tr(tVaultUnlockAgain))
	if err != nil {
		m.fail = m.redactor.Apply(err.Error())
		return nil
	}
	// The admin session and the log screens read these settings, never the configuration.
	m.RefreshAdminTimeout()
	m.refreshLogRetention()
	m.clearMessages()
	m.done(tr(tSaved))
	m.addWarning(note)
	return m.openVaultForm()
}

// runVaultActionField starts the flow of one action row.
func (m *Model) runVaultActionField(action string) tea.Cmd {
	if cmd, ok := m.runPageAction(action); ok {
		return cmd
	}
	if m.vaultBusy {
		// A vault write, or the prompt that may lead to one, is already in flight: starting a second one
		// here would race it over the same files.
		m.say(tr(tVaultWriteBusy))
		return nil
	}
	switch action {
	case vaultActionWindowKey:
		// Rebuilding the page is all there is to do: the passphrase gives this window the key.
		return m.requireAdmin(func(manage.AdminProof) tea.Cmd { return m.openVaultForm() })
	case vaultActionEncrypt:
		return m.startVaultEncrypt()
	case vaultActionPassphrase:
		return m.startVaultChangePassphrase()
	case vaultActionMakeKey, vaultActionReplaceKey, vaultActionRemoveKey:
		return m.startRecoveryKeyAction(action)
	case vaultActionStartOver:
		return m.openStartOver()
	case vaultActionMigrate:
		return m.startVaultMigrate()
	}
	return nil
}

// cancelVaultPrompt is the cancel callback every vault settings prompt shares: back to the form, unchanged.
func (m *Model) cancelVaultPrompt() tea.Cmd {
	m.screen = screenForm
	m.say(tr(tCancelled))
	return nil
}

// startVaultEncrypt asks for a new passphrase, typed masked and twice, and turns encryption on with it.
func (m *Model) startVaultEncrypt() tea.Cmd {
	m.askVaultPassphrase(screenForm, nil)
	return nil
}

// runVaultEncrypt encrypts the vault as a command and then runs next, nil for nothing.
func (m *Model) runVaultEncrypt(passphrase string, next func() tea.Cmd) tea.Cmd {
	v := m.secrets.Vault()
	if v == nil {
		m.fail = tr(tVaultNone)
		return nil
	}
	m.vaultBusy = true
	m.writes++
	m.busy = tr(tBusyEncrypting)
	store := m.store
	return func() tea.Msg {
		proof, err := manage.EncryptVault(v, passphrase)
		if err != nil {
			return vaultActionMsg{action: vaultActionEncrypt, err: err}
		}
		return vaultActionMsg{action: vaultActionEncrypt, proof: proof, procNote: joinNotes(approveOnEncrypt(proof, store, v), v.EarlierVaults()),
			passphrase: passphrase, next: next}
	}
}

// approveOnEncrypt approves every saved connection that reads a secret the vault just encrypted, the same
// way 'qconnect vault encrypt' does: the passphrase was proven a moment ago. It returns what to add to the
// outcome; a configuration that cannot be read approves nothing and says so, and the encryption stands.
func approveOnEncrypt(proof manage.AdminProof, store *config.Store, v *vault.Vault) string {
	if store == nil {
		return ""
	}
	res := manage.ApproveOnEncrypt(context.Background(), proof, v, store.Load)
	switch {
	case res.ConfigErr != nil:
		return tr(tApproveOnEncryptConfigErr, res.ConfigErr.Error())
	case res.ApproveErr != nil:
		return tr(tApproveOnEncryptErr, res.ApproveErr.Error())
	}
	var notes []string
	if len(res.Approved) > 0 {
		notes = append(notes, tr(tApproveOnEncryptDone, len(res.Approved), strings.Join(res.Approved, ", ")))
	}
	return strings.Join(append(notes, certificateCheckNotes(res.Certificates)...), ". ")
}

// handleVaultAction applies the outcome of Encrypt or ChangePassphrase. A wrong passphrase is
// reported the same short way every masked prompt of this editor would, never with the passphrase itself;
// the form stays open on every outcome, success included, freshly rebuilt from the vault's new state.
func (m *Model) handleVaultAction(msg vaultActionMsg) tea.Cmd {
	m.vaultBusy = false
	if m.writes > 0 {
		m.writes--
	}
	if m.writes == 0 {
		m.busy = ""
	}

	// The action may have unlocked the vault in this window.
	m.noteWindowKey()
	// Encrypting changes which settings apply, whether or not the action then proves admin.
	m.RefreshAdminTimeout()
	if msg.err != nil {
		if errors.Is(msg.err, vault.ErrWrongPassphrase) {
			m.fail = tr(tPassphraseWrong)
		} else {
			m.fail = m.redactor.Apply(msg.err.Error())
		}
		if msg.procNote != "" {
			m.fail += "; " + msg.procNote
		}
	} else {
		m.done(vaultActionDone(msg.action))
		m.addWarning(msg.procNote)
		// Encrypting the vault or changing its passphrase is
		// every bit the proof of admin requireAdmin's own dialog asks for (see startAdminSession): a person
		// who just typed the vault's passphrase for one of these must not be asked for it again a moment
		// later for an unrelated save.
		m.startAdminSession(msg.proof)
	}

	var recovery tea.Cmd
	if msg.err == nil && msg.passphrase != "" {
		var handOver func() tea.Cmd
		if msg.action == vaultActionCreate {
			handOver = m.handOverVault
		}
		recovery = m.makeRecoveryKey(msg.passphrase, handOver, msg.next)
	}
	if msg.next != nil || m.section != sectionVault || m.screen != screenForm {
		return recovery
	}
	// The action changed the vault's state; the form is rebuilt so its rows, the action rows included, show
	// what applies now. openVaultForm never clears status or fail, so the outcome just set above survives.
	return tea.Batch(recovery, m.openVaultForm())
}

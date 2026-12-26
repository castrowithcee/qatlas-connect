// The one-time question of the first unlock with the passphrase after the idle timeout, the admin session
// timeout and the log retention moved into the vault. The rule (whether to ask, what to write, removing the
// old fields from config.yaml with a backup) is manage.Service.PrepareSettingsTakeover; this file only shows
// the values, asks, and reports.
package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// beginSettingsTakeover asks the question after a successful 'ctrl+l' unlock. A problem is a status
// warning, never a failure of the unlock. With no value the vault can store nothing is asked and the old
// fields are removed at once.
func (m *Model) beginSettingsTakeover(proof manage.AdminProof) {
	if m.svc == nil {
		return
	}
	take, notice, err := m.svc.PrepareSettingsTakeover()
	if err != nil {
		m.warn(tr(tTakeoverWarning, m.redactor.Apply(err.Error())))
		return
	}
	if notice != "" {
		m.warn(tr(tTakeoverWarning, m.redactor.Apply(notice)))
	}
	if take == nil {
		return
	}
	m.settingsTakeover, m.settingsTakeoverBack, m.takeoverProof = take, m.screen, proof
	if !take.Ask() {
		m.answerSettingsTakeover(false)
		return
	}
	m.screen = screenConfirm
	m.clearMessages()
}

// answerSettingsTakeover applies the answer and returns to the screen the unlock came from.
func (m *Model) answerSettingsTakeover(yes bool) {
	take, back := m.settingsTakeover, m.settingsTakeoverBack
	proof := m.takeoverProof
	m.settingsTakeover, m.takeoverProof, m.screen = nil, manage.AdminProof{}, back
	res, err := take.Apply(proof, yes)
	switch {
	case err != nil:
		m.warn(tr(tTakeoverWarning, m.redactor.Apply(err.Error())))
		return
	case res.Warning != "":
		m.warn(tr(tTakeoverWarning, res.Warning))
	case yes:
		m.done(tr(tTakeoverTook, res.Backup))
	default:
		m.say(tr(tTakeoverKept, res.Backup))
	}
	m.RefreshAdminTimeout()
}

// settingsTakeoverAsk asks whether the vault takes over the old settings it is offered.
func (m *Model) settingsTakeoverAsk() ask {
	var lines []kittui.DialogLine
	for _, o := range m.settingsTakeover.Offered {
		lines = append(lines, kittui.DialogLine{Text: o.Field + ": " + o.Value})
	}
	return ask{
		title:       tAskTakeover,
		question:    tr(tTakeoverTitle),
		consequence: tr(tTakeoverConsequence),
		details:     lines,
		answers:     yesNo("{yes} take over", "{no}/{back} keep the vault's settings"),
		keep:        actNo,
	}
}

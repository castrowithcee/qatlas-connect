// Changes of the configuration file made by other programs while the editor is open: the periodic tick finds
// them, and approving checks for them first.
package tui

import (
	"errors"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// configCheckedMsg is what the tick found in the configuration file: its revision, and the decoded
// configuration where that differs from base, the revision the editor was on when it asked.
type configCheckedMsg struct {
	base, rev config.Revision
	cfg       *config.Config
	err       error
}

// checkConfig reads the file off the event loop. It answers nothing for an unchanged file, unless a note
// about an earlier change still has to go.
func (m *Model) checkConfig() tea.Cmd {
	svc, base, noted := m.svc, m.rev, m.foreignNote != ""
	return func() tea.Msg {
		msg := configCheckedMsg{base: base}
		msg.rev, msg.err = svc.Revision()
		switch {
		case msg.err != nil:
		case msg.rev != base:
			msg.cfg, msg.rev, msg.err = loadOrNew(svc)
		case !noted:
			return nil
		}
		return msg
	}
}

// loadOrNew loads the configuration; a file that is gone is an empty one, like at start.
func loadOrNew(svc *manage.Service) (*config.Config, config.Revision, error) {
	cfg, rev, err := svc.Load()
	if errors.As(err, new(*config.NotFoundError)) {
		return svc.NewConfig(), config.RevisionAbsent, nil
	}
	return cfg, rev, err
}

// apply shows a foreign change. Where input is open it only says so, and a later tick shows it. A file that
// cannot be read never replaces the shown state.
func (msg configCheckedMsg) apply(m *Model) tea.Cmd {
	if msg.base != m.rev {
		// The editor wrote or reloaded since it asked.
		return nil
	}
	name := filepath.Base(m.svc.Path())
	switch {
	case msg.err != nil:
		m.noteForeign(&m.fail, m.redactor.Apply(tr(tForeignUnreadable, name, msg.err)))
	case msg.rev == m.rev:
		m.dropForeignNote()
	case !m.idle():
		m.noteForeign(&m.warning, tr(tForeignPending, name))
	default:
		m.dropForeignNote()
		m.cfg, m.rev, m.configExists = msg.cfg, msg.rev, msg.rev != config.RevisionAbsent
		m.fillList()
		return m.refreshSources(m.keyringQueries())
	}
	return nil
}

// noteForeign puts text into dst, a message that stays. A note already given returns only where nothing is said, so a
// later message is not overwritten at every tick.
func (m *Model) noteForeign(dst *string, text string) {
	if text == m.foreignNote && (m.said() != "" || m.fail != "") {
		return
	}
	m.dropForeignNote()
	*dst, m.foreignNote = text, text
}

// dropForeignNote takes the note of an earlier tick away, and no other message.
func (m *Model) dropForeignNote() {
	if m.foreignNote == "" {
		return
	}
	if m.warning == m.foreignNote {
		m.warning = ""
	}
	if m.fail == m.foreignNote {
		m.fail = ""
	}
	m.foreignNote = ""
}

// idle reports that no input, question or write is open, so the loaded state can be replaced.
func (m *Model) idle() bool {
	switch m.screen {
	case screenNav, screenList, screenLogs, screenLogDetail:
	default:
		return false
	}
	return m.modal == nil && m.menu == nil && m.wizard == nil && m.writes == 0 && !m.vaultBusy &&
		!m.barOpen() && !m.list.Searching()
}

// changedSince reports whether the file may no longer hold the configuration of revision base.
func changedSince(svc *manage.Service, base config.Revision) bool {
	rev, err := svc.Revision()
	return err != nil || rev != base
}

// showForeignChange answers an approval the file changed under: it reloads and, where the named connection
// is still open, shows it again as it is now.
func (m *Model) showForeignChange(name string) tea.Cmd {
	file := filepath.Base(m.svc.Path())
	if err := m.reloadConfig(); err != nil {
		m.fail = m.redactor.Apply(tr(tForeignUnreadable, file, err))
		return nil
	}
	cmd := m.returnToList(name)
	if _, open := m.approvalChange(name); open {
		m.approvalDetail, m.approvalExpanded = name, false
		m.approval.reset()
		m.screen = screenConfirm
		cmd = tea.Batch(cmd, m.loadApprovalOrigin(name))
	}
	m.fail = tr(tForeignNotApproved, file)
	return cmd
}

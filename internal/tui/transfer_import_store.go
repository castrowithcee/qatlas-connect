package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// The preview of an import that brings secrets has a row for the store they go to. The choice holds for this
// import alone and never changes the default store of the configuration.

const keysImportPreviewStore = "{save} write · {back} back · {space} secret store · {up}/{down} scroll · {command} cmds · {help} help"

// showImportPreview shows the plan of the chosen mode, with the store its secrets go to by default. A keyring
// that cannot be used here is not preselected: the vault takes its place.
func (m *Model) showImportPreview(plan *manage.ImportPlan, keyringErr error) {
	e := m.imp
	store, _, err := plan.SecretStoreFor("")
	if err != nil {
		m.fail = m.redactor.Apply(err.Error())
		return
	}
	e.plan = plan
	e.hasSecrets = len(plan.SecretRoles) > 0
	e.sourceEncrypted = plan.SourceEncrypted
	e.keyringOff = keyringErr != nil
	e.storeReplaced = e.keyringOff && store == config.CredentialTypeKeyring
	if e.storeReplaced {
		store = config.CredentialTypeVault
	}
	e.view.reset()
	m.setImportStore(store)
	e.step = importPreview
}

// setImportStore sends the secrets of the import to store and words the preview for it.
func (m *Model) setImportStore(store string) {
	e := m.imp
	_, overSSH, err := e.plan.SecretStoreFor(store)
	if err != nil {
		m.fail = m.redactor.Apply(err.Error())
		return
	}
	e.store = store
	e.lines = m.importPlanLines(e.plan, store, overSSH)
}

// updateImportPreview handles a key on the preview: F2 writes, space changes the store.
func (m *Model) updateImportPreview(key tea.KeyPressMsg) tea.Cmd {
	e := m.imp
	switch {
	case keyIs(key, actSave):
		m.clearMessages()
		return m.requireAdmin(func(proof manage.AdminProof) tea.Cmd { return m.beginImportWrite(proof) })
	case e.hasSecrets && keyIs(key, actSpace):
		m.switchImportStore()
	default:
		e.view.scroll(key, halfPage(m.height))
	}
	return nil
}

// switchImportStore goes to the other of the two stores, or says why there is no other one.
func (m *Model) switchImportStore() {
	e := m.imp
	m.clearMessages()
	switch {
	case e.store != config.CredentialTypeVault:
		m.setImportStore(config.CredentialTypeVault)
	case e.keyringOff:
		m.fail = tr(tImStoreKeyringOff)
	default:
		m.setImportStore(config.CredentialTypeKeyring)
	}
}

// importStoreRow is the row of the preview that names both stores with the chosen one in brackets, or "" for
// an import without secrets.
func (m *Model) importStoreRow() string {
	e := m.imp
	if !e.hasSecrets {
		return ""
	}
	option := func(store, place string) string {
		text := valueText(storageLabel, place)
		if store == config.CredentialTypeKeyring && e.keyringOff {
			text += " " + tr(tImStoreNotAvailable)
		}
		if store == e.store {
			return "[" + text + "]"
		}
		return text
	}
	row := tr(tImStoreRow) + "  " + option(config.CredentialTypeVault, storageVault) + "  " +
		option(config.CredentialTypeKeyring, storageKeyring)
	if e.storeReplaced && e.store == config.CredentialTypeVault {
		row += "\n" + tr(tImStoreReplaced)
	}
	return row
}

// importPreviewView draws the preview with the row of the store above its question; a click on the row is the
// key that changes it.
func (m *Model) importPreviewView() string {
	e := m.imp
	question := tr(tTransferPreviewQuestion)
	row := m.importStoreRow()
	if row != "" {
		question = row + "\n" + question
	}
	view := m.linesView(tr(tImportPreviewTitle), question, m.importKeyText(), e.lines, &e.view, false)
	if row == "" {
		return view
	}
	for y, line := range strings.Split(ansi.Strip(view), "\n") {
		if strings.Contains(line, tr(tImStoreRow)) {
			m.addHit(0, m.workspaceTop()+y, m.usable(0), m.workspaceTop()+y+1, func() tea.Cmd {
				if m.imp == e && e.step == importPreview && e.working == "" {
					m.switchImportStore()
				}
				return nil
			})
		}
	}
	return view
}

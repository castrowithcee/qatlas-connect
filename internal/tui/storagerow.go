package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// The storage row is under Advanced. A system keyring that cannot be used here stays listed and is marked,
// but is not newly chosen; a credential that already uses it keeps it.

// storageChoice is the place the storage row of a credential starts on: where an existing one is, or for a
// new one (edit empty) the default store. A new one never starts on an unusable keyring.
func (m *Model) storageChoice(cred config.Credential, edit string) string {
	place := storageKeyring
	switch {
	case cred.Type != "":
		place = storagePlace(cred)
	case m.cfg.SecretStore() == config.CredentialTypeVault:
		place = storageVault
	}
	m.storeSwapped = edit == "" && place == storageKeyring && m.keyring == keyringOff
	if m.storeSwapped {
		return storageVault
	}
	return place
}

// dropUnusableKeyring moves the storage row of a new credential to the vault once the keyring turns out to be
// unusable after the form was built.
func (m *Model) dropUnusableKeyring() {
	var pages [][]field
	switch {
	case m.keyring != keyringOff:
		return
	case m.wizard != nil:
		pages = m.wizard.pages
	case m.section == sectionCredentials && m.editing == "" && m.screen == screenForm:
		pages = [][]field{m.fields}
	}
	changed := m.formState() != m.pristine
	for _, page := range pages {
		for i := range page {
			if f := &page[i]; f.label == storageLabel && f.value() == storageKeyring {
				for at, c := range f.choices {
					if c == storageVault {
						f.index, m.storeSwapped = at, true
					}
				}
			}
		}
	}
	if !changed {
		m.keepPristine()
	}
}

// keyringBlocked reports whether the keyring cannot be newly chosen in the open form.
func (m *Model) keyringBlocked() bool {
	if m.keyring != keyringOff {
		return false
	}
	return m.wizard != nil || m.editing == "" || storagePlace(m.cfg.Credentials[m.editing]) != placeKeyring
}

// refuseKeyring takes back a change of the focused storage row to an unusable keyring and says why.
func (m *Model) refuseKeyring(previous string) bool {
	f := &m.fields[m.focus]
	if f.label != storageLabel || f.value() != storageKeyring || !m.keyringBlocked() {
		return false
	}
	for i, c := range f.choices {
		if c == previous {
			f.index = i
		}
	}
	m.fail = tr(tDefaultStoreKeyringOff)
	return true
}

// takeRowKey takes a key of the focused row that the kit form must not see.
func (m *Model) takeRowKey(key tea.KeyPressMsg) bool {
	return m.isPayloadForm() && m.payloadKey(key)
}

// choiceRowText is how one value of a choice row reads, with an unusable keyring marked.
func (m *Model) choiceRowText(label, choice string) string {
	text := choiceText(valueText(label, choice))
	if label == storageLabel && choice == storageKeyring && m.keyring == keyringOff {
		text += " " + tr(tImStoreNotAvailable)
	}
	return text
}

// storageRowHint is the hint of the storage row for the place it stands on. A row that only shows
// the keyring stands whole on the smallest terminal, so its hint repeats nothing its value says.
func (m *Model) storageRowHint(f field) string {
	if f.value() == storageKeyring && f.readOnly {
		if m.keyring == keyringOff {
			return ""
		}
		return storeName()
	}
	if f.value() == storageKeyring && m.keyring == keyringOff {
		return tr(tStorageKeyringOff)
	}
	return storageHint(f.value())
}

// rowWarning is the warning of a row: the vault having taken the place of an unusable keyring, or what
// fieldWarning says.
func (m *Model) rowWarning(f field) string {
	newEntry := m.wizard != nil || (m.section == sectionCredentials && m.editing == "")
	if f.label == storageLabel && newEntry && m.storeSwapped && f.value() == storageVault {
		return tr(tStorageSwapped)
	}
	return m.fieldWarning(f)
}

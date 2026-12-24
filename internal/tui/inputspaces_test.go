package tui

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// Spaces of every kind and the joiner a person cannot see: no-break space, ideographic space, zero width joiner.
const oddSpaces = "ab\u00a0de\u3000fg\u200dhi"

// A passphrase is taken as it is typed or pasted, so a vault whose passphrase holds a no-break space opens.
func TestAPassphraseWithANoBreakSpaceUnlocksTheVault(t *testing.T) {
	const passphrase = "horse\u00a0battery"
	for _, paste := range []bool{false, true} {
		m, _ := newEncryptedVaultModel(t, filepath.Join(t.TempDir(), "qconnect"), passphrase, false)
		sizedModel(m, 140, 40)
		openSectionByName(t, m, sectionServices)
		m.openVaultUnlockPrompt(m.screen)
		m.render()
		if paste {
			m.Update(tea.PasteMsg{Content: passphrase})
		} else {
			typeText(t, m, passphrase)
		}
		pump(t, m, "enter")
		if state, err := m.secrets.Vault().State(); err != nil || state != vault.StateUnlocked || m.fail != "" {
			t.Errorf("paste %v: the vault is %v, %v, error %q", paste, state, err, m.fail)
		}
	}
}

// Every masked input keeps the spaces and joiners of a pasted value: the dialogs and the rows of a form.
func TestAMaskedInputKeepsEverySpaceAndJoiner(t *testing.T) {
	for _, c := range inputDialogCases() {
		m := c.build(t)
		m.render()
		m.Update(tea.PasteMsg{Content: oddSpaces})
		if got := typedInput(m); got != oddSpaces {
			t.Errorf("%s holds %+q, want %+q", c.name, got, oddSpaces)
		}
	}
	h := newPayloadHarness(t, false)
	h.startPayload(t, "kept", storageKeyring, "")
	h.typeText(t, "pin")
	h.press(t, "enter")
	h.m.render()
	h.m.Update(tea.PasteMsg{Content: oddSpaces})
	if f := h.m.fields[h.m.focus]; f.kind != fieldMasked || f.text != oddSpaces {
		t.Errorf("the row %q holds %+q, want %+q:\n%s", f.label, f.text, oddSpaces, ansi.Strip(h.m.render()))
	}
}

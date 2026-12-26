package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// checkRowsAtTheSmallestSize focuses every row of the open form in turn in the smallest terminal the editor
// supports: the form stays, with the mark on the row. A read-only row takes no focus and scrolls into view instead.
func checkRowsAtTheSmallestSize(t *testing.T, m *Model, where string) {
	t.Helper()
	if m.screen != screenForm || len(m.fields) == 0 {
		t.Fatalf("%s: screen %v with %d rows, want a form", where, m.screen, len(m.fields))
	}
	sizedModel(m, minimumWidth, minimumHeight)
	notice := translator(false).Lookup(kittui.TextResizeTitle)
	for i, f := range m.fields {
		// A long label wraps at a space or a hyphen.
		label, _, _ := strings.Cut(strings.Fields(labelText(f.label))[0], "-")
		if f.hidden || f.readOnly {
			continue
		}
		m.focus = i
		view := ansi.Strip(m.render())
		assertViewFits(t, view, minimumWidth, minimumHeight)
		if m.tooSmall || strings.Contains(view, notice) {
			t.Errorf("%s, row %q: the form gave way to the size notice:\n%s", where, f.label, view)
		} else if !strings.Contains(view, "> "+label) {
			t.Errorf("%s, row %q: the focused row is not on screen:\n%s", where, f.label, view)
		}
	}
	checkReadOnlyRows(t, m, where)
	sizedModel(m, navWidth, navHeight)
}

// checkReadOnlyRows goes through the open form with the keyboard, down to its end and up to its top: each read-only
// row, which never takes the focus, stands whole on one of the screens on the way.
func checkReadOnlyRows(t *testing.T, m *Model, where string) {
	t.Helper()
	missing := map[string]string{}
	for i, f := range m.fields {
		if f.hidden || !f.readOnly {
			continue
		}
		row, _ := m.kitField(f)
		value := row.Value.Text
		if row.Hint != "" {
			value += "(" + m.kitHint(string(m.kitRowID(i))) + ")"
		}
		missing[withoutSpace(m.shownLabel(f.label))] = withoutSpace(value)
	}
	if len(missing) == 0 {
		return
	}
	m.focus = m.firstEditable()
	for _, key := range []string{"down", "up"} {
		for previous := ""; ; press(t, m, key) {
			view := ansi.Strip(m.render())
			if view == previous {
				break
			}
			previous = view
			assertViewFits(t, view, minimumWidth, minimumHeight)
			for label, value := range unfocusedRows(view) {
				if want, ok := missing[label]; ok && value == want {
					delete(missing, label)
				}
			}
		}
	}
	for label, value := range missing {
		t.Errorf("%s, read-only row %q: %q never came into view whole", where, label, value)
	}
}

// unfocusedRows are the values in the boxes of a view without the focus by their label, both joined across the
// wrapped lines and without spaces.
func unfocusedRows(view string) map[string]string {
	rows := map[string]string{}
	label, value := "", ""
	for _, line := range strings.Split(view, "\n") {
		if parts := strings.Split(line, "│"); len(parts) > 2 {
			label += withoutSpace(parts[0])
			value += withoutSpace(parts[1])
			rows[label] = value
		} else {
			label, value = "", ""
		}
	}
	return rows
}

func withoutSpace(s string) string { return strings.Join(strings.Fields(s), "") }

// Every row of every form can be reached at the smallest size, in every language.
func TestEveryFormRowStandsAtTheSmallestSize(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		for _, form := range []struct {
			name string
			open func(t *testing.T) *Model
		}{
			{"connection", openedConnection("docs")},
			{"disabled connection", openedConnection("docs-off")},
			{"service", entryForm(sectionServices, "wiki")},
			{"credential", entryForm(sectionCredentials, "reader")},
			{"payload secret", entryForm(sectionCredentials, "billing")},
			{"new payload secret", func(t *testing.T) *Model {
				m := formsBase(t, navWidth, navHeight)
				openSectionByName(t, m, sectionCredentials)
				pressNewPayload(t, m)
				return m
			}},
			{"new default", newForm(sectionDefaults)},
			{"default", func(t *testing.T) *Model {
				m := formsBase(t, navWidth, navHeight)
				m.cfg.Defaults.Connections = map[string]string{"bookstack": "docs"}
				openSectionByName(t, m, sectionDefaults)
				press(t, m, "enter")
				return m
			}},
			{"copied connection", copyForm(sectionConnections, "docs")},
			{"copied service", copyForm(sectionServices, "wiki")},
			{"copied credential", copyForm(sectionCredentials, "reader")},
			{"copied payload secret", copyForm(sectionCredentials, "billing")},
			{"new token", func(t *testing.T) *Model {
				m, _ := unlockedSettingsModel(t)
				openSectionByName(t, m, sectionTokens)
				m.openForm("")
				return m
			}},
			{"copied token", func(t *testing.T) *Model {
				m, _ := unlockedSettingsModel(t)
				openSectionByName(t, m, sectionTokens)
				m.openForm("")
				m.copyFrom = "agent"
				return m
			}},
			{"general", page(sectionGeneral)},
			{"transfer", page(sectionTransfer)},
			{"update", page(sectionUpdate)},
			{"selftest", page(sectionSelftest)},
			{"unencrypted vault", page(sectionVault)},
			{"locked vault", func(t *testing.T) *Model { m, _ := lockedVaultModel(t); openVaultSection(t, m); return m }},
			{"vault", func(t *testing.T) *Model { m, _ := unlockedSettingsModel(t); openVaultSection(t, m); return m }},
			{"vault kept unlocked", func(t *testing.T) *Model { m, _ := keepUnlockedModel(t); return m }},
		} {
			checkRowsAtTheSmallestSize(t, form.open(t), form.name)
		}
	})
}

// Where an existing payload secret is stored stands whole on every platform.
func TestTheStorageOfAPayloadSecretStandsAtTheSmallestSize(t *testing.T) {
	old := platform
	t.Cleanup(func() { platform = old })
	eachLanguage(t, func(t *testing.T) {
		for _, store := range []string{config.CredentialTypeKeyring, config.CredentialTypeVault} {
			for _, platform = range []string{"linux", "darwin", "windows"} {
				m := formsBase(t, navWidth, navHeight)
				m.keyring = keyringUsable
				cred := m.cfg.Credentials["billing"]
				cred.Type = store
				mustNoError(t, m.cfg.SetCredential("billing", cred))
				openEntryForm(t, m, sectionCredentials, "billing")
				checkRowsAtTheSmallestSize(t, m, "payload secret in the "+store+" on "+platform)
			}
		}
	})
}

// The vault settings say whole why they are only shown while a vault process alone holds the vault open.
func TestTheVaultOfAProcessStandsAtTheSmallestSize(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		store, dir, _ := newTokenFixture(t)
		m := openApprovalModel(t, store, dir)
		sizedModel(m, navWidth, navHeight)
		m.Update(processAnswer(m, vaultproc.Status{PID: 4100}, nil))
		openSectionByName(t, m, sectionVault)
		if !m.vaultProcessOnly() {
			t.Fatal("the window reads the vault itself")
		}
		checkRowsAtTheSmallestSize(t, m, "vault of a process")
	})
}

// The same holds in every step of the guided setup with a new service and a new credential.
func TestEverySetupRowStandsAtTheSmallestSize(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		for step := stepService; step < stepSummary; step++ {
			m, _, _ := newModel(t)
			sizedModel(m, navWidth, navHeight)
			walkSetup(t, m, step)
			checkRowsAtTheSmallestSize(t, m, "setup "+setupTitles[step])
		}
	})
}

// What is cut to one line below a form stands whole in the explanation of a row: its warning, and the note of a
// copy on every row.
func TestWhatIsCutBelowAFormStandsInTheExplanationOfItsRow(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		m := copyForm(sectionCredentials, "billing")(t)
		at := slices.IndexFunc(m.fields, func(f field) bool { return m.rowWarning(f) != "" })
		if at < 0 {
			t.Fatal("no row has a warning")
		}
		warning, note := m.rowWarning(m.fields[at]), m.copyNote()
		m.focus = at
		m.render()
		if long := m.infoSubject().long; m.tailCut || strings.Contains(long, warning) || strings.Contains(long, note) {
			t.Errorf("with room below the form its lines are cut or stand twice: %q", long)
		}
		sizedModel(m, minimumWidth, minimumHeight)
		if view := ansi.Strip(m.render()); !m.tailCut || !strings.Contains(view, "…") {
			t.Errorf("the lines below the form are not cut:\n%s", view)
		}
		if long := m.infoSubject().long; !strings.Contains(long, warning) || !strings.Contains(long, note) {
			t.Errorf("the explanation %q lacks the warning %q or the note %q", long, warning, note)
		}
		m.focus = m.firstEditable()
		m.render()
		if long := m.infoSubject().long; !strings.Contains(long, note) {
			t.Errorf("the explanation %q of the first row lacks the note %q", long, note)
		}
	})
}

// The question whether a field of a payload secret goes stands whole at the smallest size.
func TestTheQuestionAboutAPayloadFieldStandsAtTheSmallestSize(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		m := entryForm(sectionCredentials, "billing")(t)
		m.focus = slices.IndexFunc(m.fields, func(f field) bool { return !f.hidden && f.label == "login" })
		if m.focus < 0 {
			t.Fatal("the form has no row for the field")
		}
		m.payloadRemoveAsk = true
		sizedModel(m, minimumWidth, minimumHeight)
		view := ansi.Strip(m.render())
		assertViewFits(t, view, minimumWidth, minimumHeight)
		question := tr(tFormRemoveTheField, m.shownLabel("login"))
		if m.tooSmall || !strings.Contains(strings.Join(strings.Fields(view), " "), question) {
			t.Errorf("the question %q is not on screen:\n%s", question, view)
		}
	})
}

// The same holds for the rows each provider adds, also in every step of the guided setup.
func TestEveryProviderRowStandsAtTheSmallestSize(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		reg := providerRegistry(t, 8)
		for _, id := range application.ProviderIDs(reg) {
			m, _ := providerModel(t, reg)
			sizedModel(m, navWidth, navHeight)
			m.screen = screenNav
			press(t, m, "g")
			m.wizard.provider = id
			for step := stepService; step <= stepEffects; step++ {
				m.setupShow(step)
				checkRowsAtTheSmallestSize(t, m, id+" setup "+setupTitles[step])
			}
			for _, s := range []section{sectionServices, sectionCredentials, sectionConnections} {
				m.wizard, m.screen = nil, screenNav
				openSectionByName(t, m, s)
				pressNew(t, m)
				focusField(t, m, providerLabel)
				previous := m.fields[m.focus].value()
				if at := choiceIndex(m.fields[m.focus].choices, id); at >= 0 {
					m.fields[m.focus].index = at
					m.choiceChanged(previous)
					checkRowsAtTheSmallestSize(t, m, id+" new "+m.section.entry())
				}
			}
		}
	})
}

// entryForm opens the form of an entry of formsBase.
func entryForm(s section, name string) func(t *testing.T) *Model {
	return func(t *testing.T) *Model {
		m := formsBase(t, navWidth, navHeight)
		openEntryForm(t, m, s, name)
		return m
	}
}

// openedConnection opens the form of the connection name of formsBase.
func openedConnection(name string) func(t *testing.T) *Model {
	return func(t *testing.T) *Model {
		m := formsBase(t, navWidth, navHeight)
		openConnection(t, m, name)
		return m
	}
}

// copyForm opens the form of a new entry copied from the entry name of formsBase.
func copyForm(s section, name string) func(t *testing.T) *Model {
	return func(t *testing.T) *Model {
		m := formsBase(t, navWidth, navHeight)
		openSectionByName(t, m, s)
		selectRow(m, name)
		press(t, m, "C")
		return m
	}
}

// newForm opens the form of a new entry of s.
func newForm(s section) func(t *testing.T) *Model {
	return func(t *testing.T) *Model {
		m := formsBase(t, navWidth, navHeight)
		openSectionByName(t, m, s)
		pressNew(t, m)
		return m
	}
}

// page opens the form of a settings page.
func page(s section) func(t *testing.T) *Model {
	return func(t *testing.T) *Model {
		m := formsBase(t, navWidth, navHeight)
		openSectionByName(t, m, s)
		return m
	}
}

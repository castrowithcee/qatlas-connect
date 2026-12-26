package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// checkRowsAtTheSmallestSize focuses every row of the open form in turn in the smallest terminal the editor
// supports: the form stays, with the mark on the row.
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
	sizedModel(m, navWidth, navHeight)
}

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

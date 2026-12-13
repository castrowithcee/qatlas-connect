package tui

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// The values typed into the masked rows of the click screens; they never show.
const (
	setupClickID     = "canary-click-masked-id"
	setupClickSecret = "canary-click-masked-secret"
)

// setupAt is the guided setup of an empty configuration in a terminal of width by height cells, gone on to
// step until with a new service and a new keyring credential. The steps are filled and left without a key,
// which the tests with rebound keys could not press.
func setupAt(t *testing.T, until, width, height int) *Model {
	t.Helper()
	m, _, _, _, _ := newStoreModel(t)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	m.wizard = &setup{provider: m.cfg.Providers()[0]}
	m.wizard.pages = [][]field{m.setupPage(stepProvider)}
	m.setupShow(stepService)
	for m.wizard.step < until {
		fillSetupStep(m)
		step := m.wizard.step
		m.setupNext()
		if m.wizard.step == step {
			t.Fatalf("the setup stays on step %s: %q", setupTitles[step], m.fail)
		}
	}
	m.render()
	return m
}

// fillSetupStep fills the rows of the service or credential step with a new entry, without a key.
func fillSetupStep(m *Model) {
	values := map[int]map[string]string{
		stepService:    {"name": "wiki", "base url": "https://wiki.example.invalid"},
		stepCredential: {"name": "reader", "token-id": setupClickID, "token-secret": setupClickSecret},
	}
	for label, value := range values[m.wizard.step] {
		m.field(label).input.SetValue(value)
	}
}

// setupScreens are the steps of the guided setup and its summary for the key line and click tests: a step
// with choices beside the list of the steps, with the pane and with the info mark, the credential step with a
// typed masked row, the access step with its ticks, a step on its back button, and the summary before and
// after the save.
func setupScreens() []struct {
	name  string
	build func(t *testing.T) *Model
} {
	return []struct {
		name  string
		build func(t *testing.T) *Model
	}{
		{"setup service step", func(t *testing.T) *Model { return setupAt(t, stepService, 150, 42) }},
		{"setup service step with the info mark", func(t *testing.T) *Model { return setupAt(t, stepService, 110, 40) }},
		{"setup credential step", func(t *testing.T) *Model {
			m := setupAt(t, stepCredential, 140, 40)
			m.field("token-id").input.SetValue(setupClickID)
			return m
		}},
		{"setup access step", func(t *testing.T) *Model {
			m := setupAt(t, stepEffects, 140, 40)
			m.field(effectsLabel).choices = []string{"default", "read", "create"}
			return m
		}},
		{"setup step on its back button", func(t *testing.T) *Model {
			m := setupAt(t, stepScope, 140, 40)
			press(t, m, "shift+tab")
			return m
		}},
		{"setup summary", func(t *testing.T) *Model { return setupAt(t, stepSummary, 140, 40) }},
		{"setup summary saved", func(t *testing.T) *Model {
			m := setupAt(t, stepSummary, 140, 40)
			deliver(m, m.startSetupSave())
			if m.wizard.saved == "" {
				t.Fatalf("the setup was not saved: %q", m.fail)
			}
			return m
		}},
	}
}

// Every step of the guided setup runs on the kit form beside the list of the steps, with the buttons next and
// back, which act as F2 and esc: next goes on, back goes one step back, from the service step to the provider
// table, where esc asks before it leaves.
func TestSetupStepsRunOnTheKitFormWithNextAndBack(t *testing.T) {
	m := setupAt(t, stepService, 150, 42)
	for step := stepService; step < stepSummary; step++ {
		if m.wizard.step != step || m.kf == nil {
			t.Fatalf("at step %s, want %s on the kit form (%v)", setupTitles[m.wizard.step], setupTitles[step], m.kf != nil)
		}
		fillSetupStep(m)
		assertStepDrawn(t, m, step)
		clickTarget(t, m, formTarget(t, m, formButtonItem+"0"))
	}
	if m.screen != screenSummary {
		t.Fatalf("next on the access step = screen %v, want the summary", m.screen)
	}
	press(t, m, "esc")
	for step := stepEffects; step > stepService; step-- {
		if m.wizard.step != step {
			t.Fatalf("back reached step %s, want %s", setupTitles[m.wizard.step], setupTitles[step])
		}
		clickTarget(t, m, formTarget(t, m, formButtonItem+"1"))
	}
	if m.wizard.step != stepService || m.fieldValue("name") != "wiki" {
		t.Fatalf("back kept step %s and the name %q, want the service step as typed", setupTitles[m.wizard.step], m.fieldValue("name"))
	}
	clickTarget(t, m, formTarget(t, m, formButtonItem+"1"))
	if m.screen != screenProviders {
		t.Fatalf("back on the service step = screen %v, want the provider table", m.screen)
	}
	press(t, m, "esc")
	if m.screen != screenLeave {
		t.Fatalf("esc on the first step of a started setup = screen %v, want the leave question", m.screen)
	}
}

// assertStepDrawn requires the step to show its buttons and, beside it, the list of the steps with the step
// marked, and none of the typed secrets.
func assertStepDrawn(t *testing.T, m *Model, step int) {
	t.Helper()
	plain := ansi.Strip(m.render())
	if !strings.Contains(plain, "[ F2 next ]") || !strings.Contains(plain, "[ esc back ]") ||
		!strings.Contains(plain, fmt.Sprintf("> %d %s", step+1, wordText(setupTitles[step]))) {
		t.Fatalf("step %s lacks its buttons or the list of steps:\n%s", setupTitles[step], plain)
	}
	if strings.Contains(plain, setupClickID) || strings.Contains(plain, setupClickSecret) {
		t.Fatalf("step %s shows a typed secret:\n%s", setupTitles[step], plain)
	}
}

// The effects of the access step tick in their row, as on the connection form: ticking one drops default,
// and the summary shows what was ticked.
func TestSetupEffectsTickInTheRow(t *testing.T) {
	m := setupAt(t, stepEffects, 140, 40)
	m.field(effectsLabel).choices = []string{"default", "read", "create"}
	focusField(t, m, effectsLabel)
	press(t, m, "right", "space")
	if got := m.fieldValue(effectsLabel); got != "read" || m.valuePick != nil || m.screen != screenForm {
		t.Fatalf("space on read ticked %q, picker %v, screen %v, want read in the row", got, m.valuePick != nil, m.screen)
	}
	press(t, m, "f2")
	if view := flatText(screenOf(m)); m.screen != screenSummary || !strings.Contains(view, "effects read") {
		t.Fatalf("the summary does not show the ticked effect:\n%s", view)
	}
}

// What is typed into a masked row of the setup stays in the row until the save hands it to the store: it is
// never drawn, copied by a drag, put into a message, the comparison of the kit form, the configuration or any
// file beside it, and going back and forth, or to environment variables and back, keeps it unseen.
func TestSetupKeepsTypedSecretsHiddenUntilTheStore(t *testing.T) {
	m, _, path, _, mem := newStoreModel(t)
	sizedModel(m, 140, 40)
	var seen strings.Builder
	record := func() {
		seen.WriteString(screenOf(m) + "\n" + m.View().Content + "\n" + m.status + "\n" + m.fail + "\n")
		if m.kf != nil {
			seen.WriteString(m.kf.seen + "\n" + m.kitFormState() + "\n")
		}
		if text, ok := drag(t, m, 0, 3, m.termWidth-1, m.termHeight-1); ok {
			seen.WriteString(text + "\n")
		}
	}
	walkSetup(t, m, stepScope)
	record()
	press(t, m, "esc")
	if m.wizard.step != stepCredential || m.fieldValue("token-id") != canaryID || m.fieldValue("token-secret") != canarySecret {
		t.Fatalf("back to the credential step lost what was typed: step %s", setupTitles[m.wizard.step])
	}
	record()
	focusField(t, m, storageLabel)
	selectChoice(t, m, storageEnv)
	record()
	selectChoice(t, m, storageKeyring)
	record()
	if m.fieldValue("token-id") != canaryID || m.kf.form.Values()["token-id"].Text != canaryID {
		t.Fatal("going to environment variables and back lost the typed secret")
	}
	for m.screen != screenSummary {
		press(t, m, "f2")
		record()
	}
	pump(t, m, "f2")
	record()
	if m.wizard.saved == "" {
		t.Fatalf("the setup was not saved: %q", m.fail)
	}
	for role, want := range map[string]string{"token-id": canaryID, "token-secret": canarySecret} {
		if got, err := mem.Get(context.Background(), secret.StoreKey("reader", role)); err != nil || got != want {
			t.Errorf("stored reader/%s: err %v, match %v", role, err, got == want)
		}
	}
	assertNoCanary(t, "the editor", seen.String())
	_ = filepath.WalkDir(filepath.Dir(path), func(file string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			data, _ := os.ReadFile(file)
			assertNoCanary(t, file, string(data))
		}
		return err
	})
}

// A passphrase typed into the export or the import dialog is never drawn, copied by a drag or put into a
// message, also not where the second entry differs.
func TestTransferPassphrasesStayHidden(t *testing.T) {
	for _, c := range inputDialogCases() {
		if !strings.Contains(c.name, "export passphrase") && !strings.Contains(c.name, "import passphrase") {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			m := c.build(t)
			m.Update(tea.PasteMsg{Content: setupClickSecret})
			var seen strings.Builder
			seen.WriteString(screenOf(m) + "\n" + m.View().Content + "\n")
			if text, ok := drag(t, m, 0, 3, m.termWidth-1, m.termHeight-1); ok {
				seen.WriteString(text + "\n")
			}
			pump(t, m, "enter")
			seen.WriteString(screenOf(m) + "\n" + m.status + "\n" + m.fail + "\n")
			if strings.Contains(seen.String(), setupClickSecret) {
				t.Fatalf("the passphrase shows:\n%s", seen.String())
			}
		})
	}
}

// In the guided setup enter opens the values of a choice row below it and stays on the step, esc closes only
// them; F2 goes on from the row.
func TestAChoiceRowDoesNotAdvanceTheSetup(t *testing.T) {
	m, _, _, _, _ := newStoreModel(t)
	walkSetup(t, m, stepService)
	if got := m.fields[m.focus].label; got != "service" || m.kf == nil {
		t.Fatalf("the service step opened on %q, kit form %v", got, m.kf != nil)
	}
	press(t, m, "enter")
	if !m.kf.form.Open() || m.screen != screenForm || m.wizard.step != stepService {
		t.Fatalf("enter on the service row: open %v, screen %v at step %d", m.kf.form.Open(), m.screen, m.wizard.step)
	}
	press(t, m, "esc")
	if m.kf.form.Open() || m.screen != screenForm || m.wizard.step != stepService {
		t.Fatalf("esc in the open values left screen %v at step %d", m.screen, m.wizard.step)
	}
	if view := flatText(screenOf(m)); !strings.Contains(view, "F2 next") {
		t.Errorf("the key line does not name F2 next:\n%s", view)
	}
	press(t, m, "tab")
	typeText(t, m, "wiki")
	press(t, m, "tab")
	typeText(t, m, "https://wiki.example.invalid")
	press(t, m, "shift+tab", "shift+tab", "f2")
	if m.wizard.step != stepCredential || m.fail != "" {
		t.Fatalf("F2 on the service row went to step %d, error %q", m.wizard.step, m.fail)
	}
}

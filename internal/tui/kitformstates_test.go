package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// formScene is one run through the forms of the editor. Every key it presses, and every form it opens, is
// followed by the check that the kit takes the form the rows describe and that its area is not empty.
type formScene struct {
	t     *testing.T
	m     *Model
	name  string
	trail []string
	// refused collects the refusals of all states, so one run names every state the kit does not take.
	refused *[]string
	failed  bool
	// checked is the state that passed last: a step that changes no row needs no second check.
	checked string
}

// formCase is one way into a form: model builds the editor, run opens the form by its real key path or
// opening function and works through the states that follow. To cover a new state, add a row to
// formStates (or to the list it comes from); the failure names the state and the steps that led to it.
type formCase struct {
	name  string
	model func(t *testing.T) *Model
	run   func(s *formScene)
}

// at records a step and checks the form the editor holds after it.
func (s *formScene) at(step string) {
	s.t.Helper()
	s.trail = append(s.trail, step)
	// Every form and step of the runs names only screen IDs that the help knows.
	assertKnownScreens(s.t, s.m, helpKnown)
	if s.failed || s.m.fields == nil {
		return
	}
	state := fmt.Sprint(s.m.screen, s.m.kf == nil, s.m.kitFormState())
	if state == s.checked {
		return
	}
	if reason := kitRefusal(s.m); reason != "" {
		s.refuse("the kit refuses the form: " + reason)
	}
	s.checked = state
}

// press sends keys the way a terminal does and checks the form after each.
func (s *formScene) press(keys ...string) {
	s.t.Helper()
	for _, k := range keys {
		pump(s.t, s.m, k)
		s.at(k)
	}
}

// opened requires a form on the screen and checks it.
func (s *formScene) opened(step string) {
	s.t.Helper()
	if s.m.screen != screenForm || s.m.fields == nil {
		s.t.Fatalf("[%s]: screen %v, want a form (fail %q)", step, s.m.screen, s.m.fail)
	}
	s.at(step)
}

// kitRefusal says why the kit does not take the open form, or why its area stays empty; "" where it does.
func kitRefusal(m *Model) string {
	spec, ok := m.kitFormSpec()
	if !ok {
		var rows []string
		for _, f := range m.fields {
			if _, ok := m.kitField(f); !ok && !f.hidden {
				rows = append(rows, fmt.Sprintf("%q (kind %d)", f.label, f.kind))
			}
		}
		return "no kit field for the rows " + strings.Join(rows, ", ")
	}
	if _, err := kittui.NewForm(spec, keymap, formTexts{m}); err != nil {
		return "NewForm: " + err.Error()
	}
	if m.screen != screenForm {
		return ""
	}
	m.render()
	if m.kf == nil || strings.TrimSpace(ansi.Strip(m.formArea(""))) == "" {
		return "the form area is empty"
	}
	return ""
}

// tolerantFocus tabs to the visible row label, true when it got there.
func (s *formScene) tolerantFocus(label string) bool {
	for i, f := range s.m.fields {
		if f.label == label && !f.hidden {
			// A row of a closed section is reached the way a person reaches it: by jumping to the section.
			for range sectionRank {
				if !s.m.skipped(i) {
					break
				}
				s.press("pgdown")
			}
			for range 2*len(s.m.fields) + 4 {
				if s.m.fields[s.m.focus].label == label {
					return true
				}
				s.press("tab")
			}
		}
	}
	return false
}

// walkRows works every choice, provider and tick row of the open form through each of its values.
func (s *formScene) walkRows() {
	s.t.Helper()
	var rows []field
	for _, f := range s.m.fields {
		if !f.hidden && !f.readOnly && len(f.choices) > 1 &&
			(f.kind == fieldChoice || f.kind == fieldProvider || f.kind == fieldMultiChoice) {
			rows = append(rows, f)
		}
	}
	for _, r := range rows {
		if s.tolerantFocus(r.label) {
			s.walkRow(r)
		}
	}
}

// walkRow works one row through each of its values.
func (s *formScene) walkRow(r field) {
	switch r.kind {
	case fieldProvider:
		if len(r.choices) > 4 {
			// A long catalog is covered provider by provider; see providerStates.
			return
		}
		for _, p := range s.m.fields[s.m.focus].choices {
			chooseProvider(s.t, s.m, p)
			s.at("provider " + p)
			if !s.tolerantFocus(r.label) {
				return
			}
		}
	case fieldMultiChoice:
		for range len(r.choices) {
			s.press("space", "down")
		}
	default:
		for range len(r.choices) {
			s.press("enter", "down", "enter")
		}
	}
}

// walkTabs goes once round the form with tab.
func (s *formScene) walkTabs() {
	for range len(s.m.fields) + 2 {
		s.press("tab")
	}
}

// listRow marks the named row of the open section.
func (s *formScene) listRow(name string) {
	s.t.Helper()
	if !selectRow(s.m, name) {
		s.t.Fatalf("the list has no row %q", name)
	}
}

// editAndClone opens the form of an entry to edit and then its copy, working both through.
func (s *formScene) editAndClone(sec section, name string) {
	s.t.Helper()
	openSectionByName(s.t, s.m, sec)
	s.listRow(name)
	pump(s.t, s.m, "enter")
	s.opened("edit " + name)
	s.walkRows()
	s.walkTabs()
	s.press("esc")
	if s.m.screen == screenLeave {
		s.press("d")
	}
	openSectionByName(s.t, s.m, sec)
	s.listRow(name)
	pump(s.t, s.m, "C")
	s.opened("clone " + name)
	s.walkRows()
	s.press("ctrl+s")
	s.at("save the clone")
}

// newEntry opens the form of a new entry, works it through, saves it empty, which is refused, and leaves.
func (s *formScene) newEntry(sec section) {
	s.t.Helper()
	openSectionByName(s.t, s.m, sec)
	pressNew(s.t, s.m)
	s.opened("new")
	s.walkRows()
	s.walkTabs()
	s.press("ctrl+s")
	s.at("save empty")
}

// vaultModels are the editors with and without a vault, locked and unlocked.
func vaultModels() []struct {
	name  string
	model func(t *testing.T) *Model
} {
	sized := func(m *Model) *Model { return sizedModel(m, 140, 40) }
	encrypted := func(unlocked bool) func(t *testing.T) *Model {
		return func(t *testing.T) *Model {
			dir := filepath.Join(t.TempDir(), "qconnect")
			mustNoError(t, newTestStore(t, filepath.Join(dir, "config.yaml")).Save(newTestConfig(t)))
			m, _ := newEncryptedVaultModel(t, dir, "synthetic passphrase", unlocked)
			return sized(m)
		}
	}
	return []struct {
		name  string
		model func(t *testing.T) *Model
	}{
		{"no vault", func(t *testing.T) *Model { return sized(groupModel(t)) }},
		{"unencrypted vault", func(t *testing.T) *Model { return sized(unencryptedVaultModel(t)) }},
		{"locked vault", encrypted(false)},
		{"unlocked vault", encrypted(true)},
	}
}

// entryStates are the forms of Services, Connections and Defaults: new, edit and copy of each entry of the
// table fixture, every value of every choice row, and the refused save.
func entryStates() []formCase {
	table := func(t *testing.T) *Model { return sizedModel(groupModel(t), 140, 40) }
	entries := map[section][]string{
		sectionServices:    {"wiki-main", "tracker-main"},
		sectionConnections: {"wiki-docs", "tracker-issues", "tracker-triage"},
		sectionDefaults:    {"bookstack", "tracker"},
	}
	var states []formCase
	for _, sec := range []section{sectionServices, sectionConnections, sectionDefaults} {
		states = append(states, formCase{sec.key() + " new", table, func(s *formScene) { s.newEntry(sec) }})
		for _, name := range entries[sec] {
			states = append(states, formCase{sec.key() + " " + name, table, func(s *formScene) {
				if sec == sectionDefaults {
					openSectionByName(s.t, s.m, sec)
					s.listRow(name)
					pump(s.t, s.m, "enter")
					s.opened("edit " + name)
					s.walkRows()
					return
				}
				s.editAndClone(sec, name)
			}})
		}
	}
	return states
}

// storedTextStates are the forms of entries whose stored text holds a control character, which a hand-written
// file may carry: a line break or a tab in a description or a base URL.
func storedTextStates() []formCase {
	const head = "version: 4\nservices:\n  wiki:\n    provider: bookstack\n    base_url: BASE\n" +
		"credentials:\n  reader:\n    provider: bookstack\n    type: keyring\n    description: CRED\n" +
		"connections:\n  wiki:\n    service: wiki\n    credential: reader\n    description: CONN\n"
	plain, broken := "ok", `"one\ntwo\tend"`
	var states []formCase
	for _, c := range []struct {
		what  string
		sec   section
		entry string
		file  string
	}{
		{"connection description", sectionConnections, "wiki", strings.NewReplacer("BASE", "https://wiki.example.invalid", "CRED", plain, "CONN", broken).Replace(head)},
		{"credential description", sectionCredentials, "reader", strings.NewReplacer("BASE", "https://wiki.example.invalid", "CRED", broken, "CONN", plain).Replace(head)},
		{"connection description", sectionConnections, "bell", strings.NewReplacer("BASE", "https://wiki.example.invalid", "CRED", plain, "CONN", `"a\ab"`, "  wiki:\n    service: wiki\n    credential", "  bell:\n    service: wiki\n    credential").Replace(head)},
		{"service base url", sectionServices, "wiki", strings.NewReplacer("BASE", `"https://wiki.example.invalid/\t"`, "CRED", plain, "CONN", plain).Replace(head)},
	} {
		model := func(t *testing.T) *Model {
			dir := filepath.Join(t.TempDir(), "qconnect")
			path := filepath.Join(dir, "config.yaml")
			mustNoError(t, os.MkdirAll(dir, 0o700))
			mustNoError(t, os.WriteFile(path, []byte(c.file), 0o600))
			secrets, _ := newResolver(t, dir, nil)
			m, err := buildModel(newTestStore(t, path), nil, secrets, nil)
			mustNoError(t, err)
			return sizedModel(m, 140, 40)
		}
		states = append(states, formCase{"stored " + c.what + " with a control character", model, func(s *formScene) {
			s.editAndClone(c.sec, c.entry)
		}})
	}
	return states
}

// credentialStates are the credential forms on every kind of editor: new in each place of the secrets and
// for each provider, saved in each place, copied, and the form right after the first save.
func credentialStates() []formCase {
	var states []formCase
	for _, vm := range vaultModels() {
		states = append(states,
			formCase{"credential new on " + vm.name, vm.model, func(s *formScene) { s.newEntry(sectionCredentials) }},
			formCase{"credential saved on " + vm.name, vm.model, func(s *formScene) {
				s.m.cfg.Credentials["synthetic-env"] = config.Credential{Type: config.CredentialTypeEnv,
					Values: map[string]string{"token-id": "SYNTHETIC_ID"}}
				s.m.cfg.Credentials["synthetic-vault"] = config.Credential{Type: config.CredentialTypeVault, Provider: "bookstack"}
				s.m.cfg.Credentials["synthetic-keyring"] = config.Credential{Type: config.CredentialTypeKeyring, Provider: "bookstack"}
				for _, name := range []string{"synthetic-env", "synthetic-vault", "synthetic-keyring"} {
					s.editAndClone(sectionCredentials, name)
				}
			}},
			formCase{"credential right after its first save on " + vm.name, vm.model, func(s *formScene) {
				for _, place := range []string{storageKeyring, storageVault, storageEnv} {
					openSectionByName(s.t, s.m, sectionCredentials)
					pressNew(s.t, s.m)
					typeText(s.t, s.m, "synthetic-"+place)
					s.opened("new")
					if s.tolerantFocus(storageLabel) {
						selectChoice(s.t, s.m, place)
						s.at("storage " + place)
					}
					s.press("ctrl+s")
					s.at("saved " + place)
					if s.m.screen == screenForm {
						s.walkTabs()
						s.press("esc")
					}
				}
			}})
	}
	return states
}

// payloadStates are the payload forms, whose rows are named by what a person types: new, with a field added
// and removed, saved, and copied, and with a field named like another row of the form.
func payloadStates() []formCase {
	var states []formCase
	for _, vm := range vaultModels() {
		states = append(states,
			formCase{"payload new on " + vm.name, vm.model, func(s *formScene) { s.payloadWithFields("token") }},
			formCase{"payload saved on " + vm.name, vm.model, func(s *formScene) {
				s.m.cfg.Credentials["synthetic-payload"] = config.Credential{Type: config.CredentialTypeKeyring,
					Forward: true, Fields: []string{"username", "password"}}
				s.editAndClone(sectionCredentials, "synthetic-payload")
			}})
	}
	table := vaultModels()[0].model
	for _, name := range []string{"name", "description", payloadNewLabel, storageLabel, "id", "a b"} {
		states = append(states, formCase{"payload field named " + name, table, func(s *formScene) { s.payloadWithFields(name) }})
	}
	return states
}

// payloadWithFields opens a new payload secret, adds the fields, removes the last, and saves.
func (s *formScene) payloadWithFields(names ...string) {
	s.t.Helper()
	openSectionByName(s.t, s.m, sectionCredentials)
	pump(s.t, s.m, "n", "down", "enter")
	s.opened("new payload secret")
	s.walkRows()
	for _, name := range names {
		s.focusNewField()
		typeText(s.t, s.m, name)
		s.press("enter")
		s.at("added field " + name)
	}
	s.press("shift+tab", "f8")
	s.at("remove question")
	s.press("y")
	s.walkTabs()
	s.press("ctrl+s")
	s.at("save")
}

// focusNewField puts the focus on the row that takes the name of a new payload field.
func (s *formScene) focusNewField() {
	s.t.Helper()
	if !s.tolerantFocus(payloadNewLabel) {
		s.t.Fatalf("the payload form has no new-field row")
	}
}

// settingsStates are the settings pages and the vault form on every kind of editor, as preview and as form.
func settingsStates() []formCase {
	var states []formCase
	for _, vm := range vaultModels() {
		for _, sec := range []section{sectionGeneral, sectionVault, sectionTransfer, sectionUpdate, sectionSelftest} {
			states = append(states, formCase{sec.key() + " on " + vm.name, vm.model, func(s *formScene) {
				openSectionByName(s.t, s.m, sec)
				s.opened("open")
				s.walkRows()
				s.walkTabs()
				s.press("enter", "esc")
				s.press("pgdown", "pgup", "end", "home")
			}})
		}
		states = append(states, formCase{"settings pages as preview on " + vm.name, vm.model, func(s *formScene) {
			s.m.screen = screenNav
			pump(s.t, s.m, string(rune('1'+sectionGeneral.area())))
			s.at("area")
			for range 8 {
				s.press("right")
			}
		}})
	}
	return states
}

// generalKeyStates are the General form while a key is captured and after it was bound.
func generalKeyStates() []formCase {
	return []formCase{{"general key capture", func(t *testing.T) *Model {
		keepKeys(t)
		return sizedModel(groupModel(t), 140, 40)
	}, func(s *formScene) {
		openSectionByName(s.t, s.m, sectionGeneral)
		s.opened("open")
		focusKeyRow(s.t, s.m, "help key")
		s.press("enter")
		s.press("f13")
		s.press("enter", "esc")
	}}}
}

// prefillRequest is a request to create a connection, as the core hands it over.
var prefillRequest = manage.ConnectionPrefill{Provider: "tracker", Name: "synthetic-request", Targets: []string{"octo/a"},
	Tools: []string{"tracker.issues.list"}}

// setupStates are the guided setup, every step of it for every provider with a new and with an existing
// service and credential, in each place of the secrets, forth and back, and started from a connection or a
// request.
func setupStates() []formCase {
	table := func(t *testing.T) *Model { return sizedModel(groupModel(t), 140, 40) }
	var states []formCase
	for _, provider := range []string{"bookstack", "tracker"} {
		for _, reuse := range []bool{false, true} {
			for _, place := range []string{storageKeyring, storageVault, storageEnv} {
				name := fmt.Sprintf("setup %s reuse=%t %s", provider, reuse, place)
				states = append(states, formCase{name, table, func(s *formScene) { s.setupThrough(provider, reuse, place) }})
			}
		}
	}
	states = append(states,
		formCase{"setup from a connection", table, func(s *formScene) {
			s.m.startSetupFrom("tracker-issues")
			s.setupSteps(true, storageEnv)
		}},
		formCase{"setup from a request", table, func(s *formScene) {
			s.m.startSetupFromRequest("synthetic-request", prefillRequest)
			s.setupSteps(false, storageEnv)
		}})
	return states
}

// setupThrough starts the setup, chooses the provider in its table and goes through every step.
func (s *formScene) setupThrough(provider string, reuse bool, place string) {
	s.t.Helper()
	s.m.startSetup()
	for range 100 {
		if markedProvider(s.m) == provider {
			break
		}
		pump(s.t, s.m, "down")
	}
	pump(s.t, s.m, "enter")
	s.opened("provider " + provider)
	s.setupSteps(reuse, place)
}

// setupSteps works the steps from the open one to the summary and back to the start.
func (s *formScene) setupSteps(reuse bool, place string) {
	s.t.Helper()
	for step := s.m.wizard.step; step < stepSummary; step++ {
		s.walkRows()
		s.setupStep(step, reuse, place)
		s.walkTabs()
		s.press("ctrl+s")
		if s.m.wizard.step == step {
			s.refuse("the setup stays on step " + wordText(setupTitles[step]) + ": " + s.m.fail)
			return
		}
	}
	s.at("summary")
	for s.m.screen != screenProviders && s.m.wizard != nil && s.m.wizard.step > s.m.wizard.first() {
		s.press("esc")
	}
}

// setupStep picks, after the walk, what the step is about: a new entry, or the first existing one.
func (s *formScene) setupStep(step int, reuse bool, place string) {
	switch step {
	case stepService, stepCredential:
		label, fresh := "service", newService
		if step == stepCredential {
			label, fresh = "credential", newCredential
		}
		if s.tolerantFocus(label) {
			want := fresh
			if reuse {
				want = map[string]string{"bookstack": "wiki-main", "tracker": "tracker-main"}[s.m.wizard.provider]
				if step == stepCredential {
					want = map[string]string{"bookstack": "wiki-reader", "tracker": "tracker-bot"}[s.m.wizard.provider]
				}
			}
			selectChoice(s.t, s.m, want)
			s.at(label + " " + want)
		}
		if !reuse && step == stepService {
			s.typeInto("name", "synthetic-service")
			s.typeInto("base url", "https://synthetic.example.invalid")
		}
		if !reuse && step == stepCredential {
			s.setupCredential(place)
		}
	case stepScope:
		s.typeInto("name", "synthetic-connection")
	}
}

// refuse records that the state cannot go on, with the steps that led there.
func (s *formScene) refuse(reason string) {
	if s.failed {
		return
	}
	s.failed = true
	*s.refused = append(*s.refused, fmt.Sprintf("%s: [%s] %s", s.name, strings.Join(s.trail, " > "), reason))
}

// typeInto types into the row label of the open step, as it stands.
func (s *formScene) typeInto(label, text string) {
	s.t.Helper()
	if s.tolerantFocus(label) {
		clearField(s.t, s.m)
		typeText(s.t, s.m, text)
		s.at("typed " + label)
	}
}

// setupCredential picks the place of the secrets of a new credential and fills its rows.
func (s *formScene) setupCredential(place string) {
	s.t.Helper()
	s.typeInto("name", "synthetic-credential")
	if s.tolerantFocus(storageLabel) {
		selectChoice(s.t, s.m, place)
		s.at("storage " + place)
	}
	for _, f := range s.m.fields {
		if f.hidden || f.readOnly || (f.kind != fieldMasked && f.kind != fieldEnvName) {
			continue
		}
		if f.kind == fieldMasked && place != storageEnv {
			s.typeInto(f.label, "masked-test-value")
		}
		if f.kind == fieldEnvName && place == storageEnv {
			s.typeInto(f.label, "SYNTHETIC_"+strings.ToUpper(strings.ReplaceAll(f.label, "-", "_")))
		}
	}
}

// providerStates are the forms that depend on the provider, once for every provider the build ships: the
// service, credential and connection forms with that provider chosen, and the guided setup on it.
func providerStates(t *testing.T) []formCase {
	var states []formCase
	catalog := fullCatalog(t)
	for _, id := range catalog.ProviderMetadataAll() {
		p := id.ID
		model := func(t *testing.T) *Model {
			m := fullCatalogModel(t, catalog)
			m.cfg.Services["synthetic-"+p] = config.Service{Provider: p, BaseURL: "https://synthetic.example.invalid"}
			m.cfg.Credentials["synthetic-"+p] = config.Credential{Provider: p, Type: config.CredentialTypeKeyring}
			return m
		}
		states = append(states,
			formCase{"provider " + p + " service", model, func(s *formScene) { s.newWithProvider(sectionServices, p) }},
			formCase{"provider " + p + " credential", model, func(s *formScene) { s.newWithProvider(sectionCredentials, p) }},
			formCase{"provider " + p + " connection", model, func(s *formScene) { s.newWithProvider(sectionConnections, p) }},
			formCase{"provider " + p + " setup", model, func(s *formScene) { s.setupPages(p) }})
	}
	return states
}

// setupPages opens every step of the guided setup on the provider with the opening function of the setup, as
// the steps are built from the provider alone, and works each through its choices and storage places.
func (s *formScene) setupPages(provider string) {
	s.t.Helper()
	s.m.wizard = &setup{provider: provider}
	s.m.wizard.pages = [][]field{s.m.setupPage(stepProvider)}
	for step := stepService; step < stepSummary; step++ {
		s.m.setupShow(step)
		s.opened("step " + wordText(setupTitles[step]))
		s.walkRows()
		s.walkTabs()
		if step == stepCredential && s.tolerantFocus(storageLabel) {
			s.press("enter", "down", "enter", "enter", "down", "enter")
		}
	}
}

// newWithProvider opens the form of a new entry, chooses the provider and works the rows it brings through.
func (s *formScene) newWithProvider(sec section, p string) {
	s.t.Helper()
	openSectionByName(s.t, s.m, sec)
	pressNew(s.t, s.m)
	s.opened("new")
	if s.tolerantFocus(providerLabel) {
		chooseProvider(s.t, s.m, p)
		s.at("provider " + p)
	}
	s.walkRows()
	s.walkTabs()
}

// tokenStates are the agent token form: new and copied, in an unlocked admin session.
func tokenStates() []formCase {
	model := func(t *testing.T) *Model {
		store, dir, v := newTokenFixture(t)
		fixtureToken(t, v, "synthetic-token", nil, "personal")
		return sizedModel(openApprovalModel(t, store, dir), 140, 40)
	}
	return []formCase{{"token new and copy", model, func(s *formScene) {
		openSectionByName(s.t, s.m, sectionTokens)
		pump(s.t, s.m, "n")
		unlockWithAdminPassphrase(s.t, s.m, tokenPassphrase)
		s.opened("new")
		s.walkRows()
		s.walkTabs()
		s.press("esc")
		s.listRow("synthetic-token")
		pump(s.t, s.m, "C")
		s.opened("copy")
		s.walkTabs()
	}}}
}

// Every form of the editor in every state it can reach runs on the kit form: the kit accepts the rows, and
// the area of the form is never empty. Without this a page the kit refuses would be drawn empty and could
// only be left.
func TestEveryFormStateRunsOnTheKitForm(t *testing.T) {
	var states []formCase
	for _, list := range [][]formCase{entryStates(), credentialStates(), payloadStates(), settingsStates(),
		generalKeyStates(), setupStates(), tokenStates(), providerStates(t), storedTextStates()} {
		states = append(states, list...)
	}
	var refused []string
	for _, st := range states {
		t.Run(st.name, func(t *testing.T) {
			st.run(&formScene{t: t, m: st.model(t), name: st.name, refused: &refused})
		})
	}
	if len(refused) > 0 {
		t.Errorf("the kit refuses %d form states:\n%s", len(refused), strings.Join(refused, "\n"))
	}
}

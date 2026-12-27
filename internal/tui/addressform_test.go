package tui

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/uiprefs"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// mailModel is an editor over an empty configuration whose first provider is the one with two addresses.
func mailModel(t *testing.T) (*Model, *config.Store) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qconnect")
	store := config.NewStore(filepath.Join(dir, "config.yaml"), mailCatalog{ProviderCatalog: testCatalog(t), only: true})
	secrets, _ := newResolver(t, dir, nil)
	m, err := buildModel(store, nil, secrets, nil)
	mustNoError(t, err)
	return m, store
}

func addressField(t *testing.T, m *Model, purpose, part string) field {
	t.Helper()
	for _, f := range m.fields {
		if f.addr != nil && f.addr.purpose == purpose && f.addr.part == part {
			return f
		}
	}
	t.Fatalf("the form has no %s of %s", part, purpose)
	return field{}
}

// enterAddress replaces the value of the row of one part of an address.
func enterAddress(t *testing.T, m *Model, purpose, part, value string) {
	t.Helper()
	focusField(t, m, addressField(t, m, purpose, part).label)
	clearField(t, m)
	typeText(t, m, value)
}

func newServiceForm(t *testing.T) (*Model, *config.Store) {
	t.Helper()
	m, store := mailModel(t)
	openSectionByName(t, m, sectionServices)
	pressNew(t, m)
	if m.screen != screenForm {
		t.Fatalf("screen = %v, want the new service", m.screen)
	}
	typeText(t, m, "mail")
	return m, store
}

func savedAddresses(t *testing.T, store *config.Store) map[string]string {
	t.Helper()
	cfg, err := store.Load()
	mustNoError(t, err)
	return cfg.Services["mail"].Addresses
}

// The service form asks for server, port and encryption of each address instead of a URL; the port follows the
// encryption unless the person changed it.
func TestServiceFormEntersAddressesInParts(t *testing.T) {
	m, store := newServiceForm(t)
	if !m.field("base url").hidden {
		t.Error("the base url row is shown for a provider without one")
	}
	enterAddress(t, m, "receive", addrHost, "a.example.test")
	enterAddress(t, m, "send", addrHost, "b.example.test")
	focusField(t, m, addressField(t, m, "receive", addrForm).label)
	selectChoice(t, m, "imap+starttls")
	if got := addressField(t, m, "receive", addrPort).text; got != "143" {
		t.Errorf("port after STARTTLS = %q, want 143", got)
	}
	enterAddress(t, m, "send", addrPort, "2465")
	focusField(t, m, addressField(t, m, "send", addrForm).label)
	selectChoice(t, m, "smtp+starttls")
	if got := addressField(t, m, "send", addrPort).text; got != "2465" {
		t.Errorf("a changed port became %q", got)
	}
	press(t, m, "ctrl+s")
	want := map[string]string{"receive": "imap+starttls://a.example.test:143", "send": "smtp+starttls://b.example.test:2465"}
	if got := savedAddresses(t, store); !maps.Equal(got, want) || m.fail != "" {
		t.Fatalf("saved %v, fail %q, want %v", got, m.fail, want)
	}
	checkSavedMailForm(t, m)
}

// checkSavedMailForm reopens the saved service and reads what the form, the list and the details say about it.
func checkSavedMailForm(t *testing.T, m *Model) {
	t.Helper()
	openEntryForm(t, m, sectionServices, "mail")
	if addressField(t, m, "send", addrHost).text != "b.example.test" || addressField(t, m, "send", addrPort).text != "2465" ||
		m.dirty() {
		t.Errorf("reopened send = %+v, dirty %v", addressField(t, m, "send", addrHost), m.dirty())
	}
	if list := m.cells("mail")[1]; !strings.Contains(list, "Server to receive: a.example.test:143") ||
		!strings.Contains(list, "STARTTLS") {
		t.Errorf("list = %q", list)
	}
	var facts []string
	for _, f := range m.detailFacts("mail", tabOverview) {
		facts = append(facts, f.label+" "+f.value)
	}
	if text := strings.Join(facts, "\n"); !strings.Contains(text, "Server to send b.example.test:2465 · Encrypted after") ||
		strings.Contains(text, "Base URL") {
		t.Errorf("facts = %q", text)
	}
}

// A refused address stands at its row without quoting it, and nothing is saved.
func TestServiceFormRefusesAddresses(t *testing.T) {
	const marker = "marker-value"
	for _, c := range []struct{ part, value, want string }{
		{addrHost, "imaps://" + marker, "without a scheme"},
		{addrHost, marker + ":993", "port row"},
		{addrHost, marker + "/x", "anything after it"},
		{addrHost, marker + "@host", "not a server name"},
		{addrHost, "", "Enter the server name"},
		{addrPort, "70000", "from 1 to 65535"},
	} {
		m, store := newServiceForm(t)
		enterAddress(t, m, "receive", addrHost, "a.example.test")
		enterAddress(t, m, "send", addrHost, "b.example.test")
		enterAddress(t, m, "receive", c.part, c.value)
		press(t, m, "ctrl+s")
		row := addressField(t, m, "receive", c.part)
		problems := strings.Join(m.fieldProblems(row), " ")
		if !strings.Contains(problems, c.want) || strings.Contains(problems+m.fail+m.said(), marker) ||
			m.fields[m.focus].label != row.label {
			t.Errorf("%s %q: problems %q, fail %q, want %q at the row", c.part, c.value, problems, m.fail, c.want)
		}
		if cfg, err := store.Load(); err == nil && len(cfg.Services) > 0 {
			t.Errorf("%q was saved: %+v", c.value, cfg.Services)
		}
	}
}

// Choosing another provider drops the addresses typed for the previous one.
func TestServiceFormDropsAddressesOfAnotherProvider(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	store := config.NewStore(filepath.Join(dir, "config.yaml"), mailCatalog{ProviderCatalog: testCatalog(t)})
	secrets, _ := newResolver(t, dir, nil)
	m, err := buildModel(store, nil, secrets, nil)
	mustNoError(t, err)
	openSectionByName(t, m, sectionServices)
	pressNew(t, m)
	choose := func(id string) {
		t.Helper()
		focusField(t, m, providerLabel)
		m.choose(id)
	}
	choose("testmail")
	enterAddress(t, m, "receive", addrHost, "a.example.test")
	choose("bookstack")
	if slices.ContainsFunc(m.fields, func(f field) bool { return f.addr != nil }) || m.field("base url").hidden {
		t.Fatalf("fields = %+v, want the base url and no address", m.fields)
	}
	choose("testmail")
	if addressField(t, m, "receive", addrHost).text != "" || !m.field("base url").hidden {
		t.Error("the address of before came back, or the base url stayed")
	}
}

// The form draws in both languages and at the small sizes without losing its rows.
func TestAddressRowsDrawInBothLanguages(t *testing.T) {
	m, _ := newServiceForm(t)
	for _, c := range []struct {
		lang i18n.Lang
		want []string
	}{
		{i18n.English, []string{"Server to receive", "Server to send", "port", "Encrypted from the start of the connection (TLS)"}},
		{i18n.German, []string{"Server zum Empfangen", "Server zum Senden", "Port", "Verschlüsselt ab Verbindungsbeginn (TLS)"}},
	} {
		old := uiLang
		uiLang = c.lang
		m.fields = m.buildFields("")
		m.focus = m.firstEditable()
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 48})
		view := ansi.Strip(m.View().Content)
		t.Log("\n" + view)
		for _, want := range c.want {
			if !strings.Contains(view, want) {
				t.Errorf("%s lacks %q:\n%s", c.lang, want, view)
			}
		}
		for _, size := range [][2]int{{40, 16}, {80, 24}} {
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			focusField(t, m, addressField(t, m, "send", addrForm).label)
			if view := ansi.Strip(m.View().Content); !strings.Contains(view, "> encr") && !strings.Contains(view, "> Versch") {
				t.Errorf("%s %v does not show the focused row:\n%s", c.lang, size, view)
			}
		}
		uiLang = old
	}
}

// mailDevices are two own devices, one to receive at and one to send at.
type mailDevices struct{ receive, send *ownDevice }

func address(form config.AddressForm, d *ownDevice) string {
	return string(form) + strings.TrimPrefix(d.URL, "https")
}

// mailWorld is an editor on the connections, over the approved connection "work" of the service "mail", in an
// encrypted vault with an open admin session. Its test fails at TLS until the service trusts both devices.
func mailDeviceWorld(t *testing.T, d mailDevices) certWorld {
	t.Helper()
	settleAtOnce(t)
	dir := filepath.Join(t.TempDir(), "qconnect")
	store := config.NewStore(filepath.Join(dir, "config.yaml"), mailCatalog{ProviderCatalog: testCatalog(t)})
	cfg := store.New()
	mustNoError(t, cfg.SetService("mail", config.Service{Provider: "testmail", Addresses: map[string]string{
		"receive": address(config.AddressIMAPS, d.receive), "send": address(config.AddressSMTPS, d.send)}}))
	mustNoError(t, cfg.SetCredential("reader", config.Credential{Provider: "testmail", Type: config.CredentialTypeVault}))
	mustNoError(t, cfg.SetConnection("work", config.Connection{Service: "mail", Credential: "reader"}))
	mustNoError(t, store.Save(cfg))
	secrets, _ := newVaultResolver(t, dir)
	mustNoError(t, secrets.SetVault("reader", "token", "synthetic-token",
		func(string) (string, error) { return certTrustPassphrase, nil }))
	_, err := approval.Approve(cfg, secrets.Vault(), nil)
	mustNoError(t, err)
	m := openApprovalModel(t, store, dir)
	m.tester = logged(func(context.Context, string) (provider.Class, error) {
		cfg, err := store.Load()
		if err != nil {
			return "", err
		}
		trusted := cfg.Services["mail"].CACertificates
		if strings.Contains(trusted, d.receive.pem()) && strings.Contains(trusted, d.send.pem()) {
			return provider.ClassOK, nil
		}
		return provider.ClassTLS, nil
	})
	m.requireAdmin(func(manage.AdminProof) tea.Cmd { return nil })
	unlockWithAdminPassphrase(t, m, certTrustPassphrase)
	openSectionByName(t, m, sectionConnections)
	return certWorld{m: m, store: store, dir: dir}
}

// Each address that needs it is asked about, one after the other, naming address and purpose.
func TestOwnDeviceIsAskedForEveryAddress(t *testing.T) {
	d := mailDevices{newOwnDevice(t, nil), newOwnDevice(t, nil)}
	w := mailDeviceWorld(t, d)
	pump(t, w.m, "t")
	for i, name := range []string{"Server to receive", "Server to send"} {
		if w.m.device == nil || !strings.Contains(askedText(w.m), name) {
			t.Fatalf("no question naming %q: %q, fail %q", name, askedText(w.m), w.m.fail)
		}
		asked := strings.Join(strings.Fields(askedText(w.m)), " ")
		if !strings.Contains(asked, "at all of its addresses") || !strings.Contains(asked, "send smtps://") {
			t.Errorf("the question does not say where the certificate counts: %q", asked)
		}
		// The second device is new as well: the certificate trusted for the first one is not replaced.
		if strings.Contains(asked, "has changed") || strings.Contains(asked, "already trusts") {
			t.Errorf("a new device is called changed: %q", asked)
		}
		if i == 1 {
			pump(t, w.m, "i")
			if asked = askedText(w.m); !strings.Contains(asked, "New, shown by") || !strings.Contains(asked, "Kept, already") {
				t.Errorf("the details do not tell the new certificate from the kept one: %q", asked)
			}
		}
		pump(t, w.m, "y")
	}
	cfg, err := w.store.Load()
	mustNoError(t, err)
	trusted := cfg.Services["mail"].CACertificates
	if w.m.testClass != provider.ClassOK || !strings.Contains(trusted, d.receive.pem()) ||
		!strings.Contains(trusted, d.send.pem()) || !isApproved(t, w.dir, certTrustPassphrase, cfg, "work") {
		t.Errorf("test %q, fail %q, certificates %d", w.m.testClass, w.m.fail, strings.Count(trusted, "BEGIN"))
	}
}

// A no changes nothing for that address and the next one is still asked.
func TestOwnDeviceDeclinedForOneAddress(t *testing.T) {
	d := mailDevices{newOwnDevice(t, nil), newOwnDevice(t, nil)}
	w := mailDeviceWorld(t, d)
	pump(t, w.m, "t", "n")
	if w.m.device == nil || !strings.Contains(askedText(w.m), "Server to send") {
		t.Fatalf("no second question: %q", askedText(w.m))
	}
	pump(t, w.m, "y")
	cfg, err := w.store.Load()
	mustNoError(t, err)
	trusted := cfg.Services["mail"].CACertificates
	if w.m.device != nil || strings.Contains(trusted, d.receive.pem()) || !strings.Contains(trusted, d.send.pem()) {
		t.Errorf("question %v, certificates %d, status %q", w.m.device, strings.Count(trusted, "BEGIN"), w.m.said())
	}
}

// The late read of a round that was left asks nothing.
func TestALateReadOfALeftRoundAsksNothing(t *testing.T) {
	d := mailDevices{newOwnDevice(t, nil), newOwnDevice(t, nil)}
	w := mailDeviceWorld(t, d)
	pump(t, w.m, "t")
	_, cmd := w.m.Update(keyMsg("n"))
	w.m.closePick()
	w.m.Update(cmd())
	if w.m.device != nil {
		t.Errorf("the left round still asks: %q", askedText(w.m))
	}
}

// The guided setup takes the addresses in parts, names each before it saves, and writes them.
func TestGuidedSetupWithAddresses(t *testing.T) {
	m, store := mailModel(t)
	m.screen = screenNav
	press(t, m, "g", "enter")
	press(t, m, "tab")
	typeText(t, m, "mail")
	enterAddress(t, m, "receive", addrHost, "imaps://a.example.test")
	enterAddress(t, m, "send", addrHost, "b.example.test")
	press(t, m, "ctrl+s")
	if m.wizard.step != stepService || len(m.fieldProblems(addressField(t, m, "receive", addrHost))) == 0 {
		t.Fatalf("step %d, fail %q, want the address refused at its row", m.wizard.step, m.fail)
	}
	enterAddress(t, m, "receive", addrHost, "a.example.test")
	press(t, m, "ctrl+s")
	press(t, m, "tab")
	typeText(t, m, "reader")
	focusField(t, m, "token")
	typeText(t, m, canaryID)
	focusField(t, m, storageLabel)
	selectChoice(t, m, storageKeyring)
	press(t, m, "ctrl+s", "ctrl+s", "ctrl+s")
	if m.wizard.step != stepSummary {
		t.Fatalf("step %d, fail %q, want the summary", m.wizard.step, m.fail)
	}
	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"Server to receive: a.example.test:993", "Server to send: b.example.test:465",
		"Encrypted from the start"} {
		if !strings.Contains(view, want) {
			t.Errorf("summary lacks %q:\n%s", want, view)
		}
	}
	pump(t, m, "ctrl+s")
	want := map[string]string{"receive": "imaps://a.example.test:993", "send": "smtps://b.example.test:465"}
	if got := savedAddresses(t, store); !maps.Equal(got, want) {
		t.Fatalf("saved %v, fail %q, want %v", got, m.fail, want)
	}
}

// A service that is reused gets the secret before anything is saved, so its addresses stand where it is chosen.
func TestGuidedSetupNamesTheAddressesOfAReusedService(t *testing.T) {
	m, store := mailModel(t)
	cfg := store.New()
	mustNoError(t, cfg.SetService("mail", config.Service{Provider: "testmail",
		Addresses: map[string]string{"receive": "imaps://a.example.test:993", "send": "smtps://b.example.test:465"}}))
	mustNoError(t, store.Save(cfg))
	mustNoError(t, m.reloadConfig())
	m.screen = screenNav
	press(t, m, "g", "enter")
	view := strings.Join(strings.Fields(ansi.Strip(m.View().Content)), " ")
	for _, want := range []string{"sends your secret to", "a.example.test:993", "b.example.test:465"} {
		if !strings.Contains(view, want) {
			t.Errorf("the step lacks %q:\n%s", want, view)
		}
	}
}

func shownView(m *Model) string {
	return strings.Join(strings.Fields(ansi.Strip(m.View().Content)), " ")
}

// Saving a connection may approve it, so its form says where the secret goes, scrolling with its rows, and
// follows the chosen service.
func TestTheConnectionFormNamesWhereTheSecretGoes(t *testing.T) {
	d := mailDevices{newOwnDevice(t, nil), newOwnDevice(t, nil)}
	w := mailDeviceWorld(t, d)
	cfg, err := w.store.Load()
	mustNoError(t, err)
	long := strings.Repeat("a-long-name.", 15) + "example.test:465"
	mustNoError(t, cfg.SetService("other", config.Service{Provider: "testmail",
		Addresses: map[string]string{"receive": "imaps://c.example.test:993", "send": "smtps://" + long}}))
	mustNoError(t, w.store.Save(cfg))
	mustNoError(t, w.m.reloadConfig())
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		useLanguage(t, lang)
		pressNew(t, w.m)
		for _, size := range []tea.WindowSizeMsg{{Width: 120, Height: 40}, {Width: 80, Height: 24}, {Width: 40, Height: 24}} {
			w.m.Update(size)
			assertViewFits(t, w.m.render(), size.Width, size.Height)
			if w.m.fields[w.m.focus].label != "name" {
				t.Errorf("%s %v: the opened form focuses %q", lang, size, w.m.fields[w.m.focus].label)
			}
			// A narrow form shows its sections in one column, which may have to be scrolled to the line.
			for range len(w.m.fields) {
				if size.Width >= 100 || strings.Contains(shownView(w.m), "127.0.0.1") {
					break
				}
				press(t, w.m, "down")
			}
			if view := shownView(w.m); !strings.Contains(view, "127.0.0.1") {
				t.Errorf("%s %v: the form does not say where the secret goes:\n%s", lang, size, view)
			}
			for range len(w.m.fields) {
				if w.m.fields[w.m.focus].label == "name" {
					break
				}
				press(t, w.m, "up")
			}
		}
		w.m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		press(t, w.m, "esc")
	}
	useLanguage(t, i18n.English)
	openEntryForm(t, w.m, sectionConnections, "work")
	focusField(t, w.m, serviceLabel)
	selectChoice(t, w.m, "other")
	if where := w.m.secretGoesTo(); !strings.Contains(where, "c.example.test:993") || !strings.Contains(where, long) {
		t.Errorf("line = %q, want the whole addresses of the chosen service", where)
	}
	if view := strings.ReplaceAll(shownView(w.m), " ", ""); !strings.Contains(view, "c.example.test:993") {
		t.Errorf("the form does not show the chosen service:\n%s", view)
	}
}

// A wide form shows one section at a time: the one it opens on names the recipient, and so does the one of the
// service, both following a change of it.
func TestAWideConnectionFormOpensOnTheRecipient(t *testing.T) {
	w := mailDeviceWorld(t, mailDevices{newOwnDevice(t, nil), newOwnDevice(t, nil)})
	cfg, err := w.store.Load()
	mustNoError(t, err)
	mustNoError(t, cfg.SetService("other", config.Service{Provider: "testmail", Addresses: map[string]string{
		"receive": "imaps://c.example.test:993", "send": "smtps://d.example.test:465"}}))
	mustNoError(t, w.store.Save(cfg))
	mustNoError(t, w.m.reloadConfig())
	lines := func(want string) {
		t.Helper()
		spec, ok := w.m.kitFormSpec()
		var sections []string
		for _, f := range spec.Fields {
			if f.ID == kitRecipientID || f.ID == kitRecipientFirstID {
				sections = append(sections, string(f.Section))
				if !strings.Contains(w.m.kf.form.Values()[f.ID].Text, want) {
					t.Errorf("%s = %q, want %s", f.ID, w.m.kf.form.Values()[f.ID].Text, want)
				}
			}
		}
		if !ok || !slices.Equal(sections, []string{secGeneral, secService}) {
			t.Errorf("the recipient stands in %q", sections)
		}
	}
	opens := map[string]func(){
		"new":  func() { pressNew(t, w.m) },
		"edit": func() { openEntryForm(t, w.m, sectionConnections, "work") },
		"copy": func() { openSectionByName(t, w.m, sectionConnections); selectRow(w.m, "work"); pump(t, w.m, "C") },
	}
	for name, open := range opens {
		for _, size := range []tea.WindowSizeMsg{{Width: 150, Height: 42}, {Width: 120, Height: 40}} {
			w.m.Update(size)
			openSectionByName(t, w.m, sectionConnections)
			open()
			selected := w.m.fieldValue(serviceLabel)
			if view := shownView(w.m); w.m.screen != screenForm || selected != "mail" || !strings.Contains(view, "127.0.0.1") {
				t.Errorf("%s %v: service %q, the opened form does not name the recipient:\n%s", name, size, selected, view)
			}
			lines("127.0.0.1")
			focusField(t, w.m, serviceLabel)
			selectChoice(t, w.m, "other")
			lines("d.example.test:465")
			if view := shownView(w.m); !strings.Contains(view, "c.example.test:993") {
				t.Errorf("%s %v: the service section names the former recipient:\n%s", name, size, view)
			}
			press(t, w.m, "esc", "y")
		}
	}
}

// After a save was refused because the file changed, the open form names the address the next save approves.
func TestTheConnectionFormNamesAnAddressChangedMeanwhile(t *testing.T) {
	d := mailDevices{newOwnDevice(t, nil), newOwnDevice(t, nil)}
	w := mailDeviceWorld(t, d)
	pressNew(t, w.m)
	typeText(t, w.m, "second")
	cfg, err := w.store.Load()
	mustNoError(t, err)
	cfg.Services["mail"].Addresses["send"] = "smtps://b.example.test:465"
	mustNoError(t, w.store.Save(cfg))
	pump(t, w.m, "ctrl+s")
	if after, err := w.store.Load(); err != nil || after.Connections["second"].Service != "" {
		t.Fatalf("the first save wrote over the change: %v", err)
	}
	if view := shownView(w.m); w.m.screen != screenForm || !strings.Contains(view, "b.example.test:465") {
		t.Errorf("the form names the former address:\n%s", view)
	}
}

// The steps after the service keep the line, also for an address changed while the setup is open.
func TestGuidedSetupKeepsNamingTheAddresses(t *testing.T) {
	w := mailDeviceWorld(t, mailDevices{newOwnDevice(t, nil), newOwnDevice(t, nil)})
	m := w.m
	m.screen = screenNav
	press(t, m, "g")
	press(t, m, "enter", "down", "enter")
	if m.wizard.step != stepService || !strings.Contains(shownView(m), "127.0.0.1") {
		t.Fatalf("step %d does not name the addresses:\n%s", m.wizard.step, shownView(m))
	}
	cfg, err := w.store.Load()
	mustNoError(t, err)
	cfg.Services["mail"].Addresses["send"] = "smtps://b.example.test:465"
	mustNoError(t, w.store.Save(cfg))
	press(t, m, "ctrl+s")
	mustNoError(t, m.reloadConfig())
	if m.wizard.step <= stepService || !strings.Contains(shownView(m), "b.example.test:465") {
		t.Errorf("step %d does not name the changed address:\n%s", m.wizard.step, shownView(m))
	}
}

// A step of the setup without the service row names the recipient once, on its first section.
func TestTheCredentialStepNamesTheRecipientInSight(t *testing.T) {
	w := mailDeviceWorld(t, mailDevices{newOwnDevice(t, nil), newOwnDevice(t, nil)})
	m := w.m
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.screen = screenNav
	press(t, m, "g")
	press(t, m, "enter", "down", "enter")
	press(t, m, "ctrl+s")
	if m.wizard.step != stepCredential {
		t.Fatalf("step %d, want the credential", m.wizard.step)
	}
	focusField(t, m, "credential")
	selectChoice(t, m, newCredential)
	spec, _ := m.kitFormSpec()
	if !slices.ContainsFunc(spec.Fields, func(f kittui.FormField) bool { return f.Section == kittui.SectionID(secAdvanced) }) {
		t.Fatal("the step for a new credential has no advanced section")
	}
	var found []kittui.FormField
	for _, f := range spec.Fields {
		if f.ID == kitRecipientID || f.ID == kitRecipientFirstID {
			found = append(found, f)
		}
	}
	if view := shownView(m); len(found) != 1 || found[0].Section == kittui.SectionID(secAdvanced) ||
		!strings.Contains(view, "127.0.0.1") {
		t.Errorf("fields %v:\n%s", found, view)
	}
}

// A connection set up on a service with two addresses is approved for exactly these by its own save.
func TestASavedConnectionIsApprovedForItsAddresses(t *testing.T) {
	d := mailDevices{newOwnDevice(t, nil), newOwnDevice(t, nil)}
	w := mailDeviceWorld(t, d)
	pressNew(t, w.m)
	typeText(t, w.m, "second")
	pump(t, w.m, "ctrl+s")
	cfg, err := w.store.Load()
	mustNoError(t, err)
	if !isApproved(t, w.dir, certTrustPassphrase, cfg, "second") {
		t.Fatalf("not approved: fail %q, status %q", w.m.fail, w.m.said())
	}
	service := cfg.Services["mail"]
	service.Addresses = maps.Clone(service.Addresses)
	service.Addresses["send"] = "smtps://b.example.test:465"
	mustNoError(t, cfg.SetService("mail", service))
	if isApproved(t, w.dir, certTrustPassphrase, cfg, "second") {
		t.Error("the approval also counts for another address")
	}
}

// On a short terminal every row of a form stays usable and the addresses the secret goes to can be scrolled
// into view whole.
func TestShortFormsKeepNamingTheAddressOnEveryRow(t *testing.T) {
	fixtures, err := filepath.Abs(visualDir)
	mustNoError(t, err)
	for _, form := range formScreens {
		if form.name != "connection" && form.name != "setup step" {
			continue
		}
		for _, width := range []int{40, 59} {
			visualSetup(t, true)
			m := visualModel(t, fixtures, width, minimumHeight, uiprefs.ThemeQatlasDark)
			form.open(t, m)
			m.Update(tea.WindowSizeMsg{Width: width, Height: minimumHeight})
			walkShortForm(t, m, fmt.Sprintf("%s %d", form.name, width), "wiki.example.invalid")
		}
	}
	hosts := []string{"receive.a-long-server-name.example.test", "send.a-long-server-name.example.test"}
	for _, setup := range []bool{false, true} {
		for _, height := range []int{15, 16} {
			w := mailDeviceWorld(t, mailDevices{newOwnDevice(t, nil), newOwnDevice(t, nil)})
			cfg, err := w.store.Load()
			mustNoError(t, err)
			cfg.Services["mail"].Addresses["receive"] = "imaps://" + hosts[0] + ":993"
			cfg.Services["mail"].Addresses["send"] = "smtps://" + hosts[1] + ":465"
			mustNoError(t, w.store.Save(cfg))
			mustNoError(t, w.m.reloadConfig())
			if setup {
				w.m.screen = screenNav
				press(t, w.m, "g")
				press(t, w.m, "enter", "down", "enter")
			} else {
				pressNew(t, w.m)
			}
			w.m.Update(tea.WindowSizeMsg{Width: 40, Height: height})
			walkShortForm(t, w.m, fmt.Sprintf("two addresses, setup %v, height %d", setup, height),
				hosts[0]+":993", hosts[1]+":465")
		}
	}
}

// valueColumn is what stands in the value boxes of a view without the focus, joined across the wrapped lines.
func valueColumn(view string) string {
	var values strings.Builder
	for _, line := range strings.Split(view, "\n") {
		if parts := strings.Split(line, "│"); len(parts) > 2 {
			values.WriteString(strings.ReplaceAll(parts[1], " ", ""))
		}
	}
	return values.String()
}

// walkShortForm goes through the open form from its top: it never asks for a larger terminal, every row that
// gets the focus shows on screen, and each wanted text comes whole into the value column of one view.
func walkShortForm(t *testing.T, m *Model, name string, want ...string) {
	t.Helper()
	for range 3 * len(m.fields) {
		press(t, m, "up")
	}
	shown, values := map[string]bool{}, ""
	for range 3 * len(m.fields) {
		view := ansi.Strip(m.render())
		if strings.Contains(view, "Resize terminal") {
			t.Fatalf("%s at %q:\n%s", name, m.fields[m.focus].label, view)
		}
		label := m.fields[m.focus].label
		shown[label] = shown[label] || strings.Contains(view, "> "+strings.Fields(labelText(label))[0])
		values += "\n" + valueColumn(view)
		press(t, m, "down")
	}
	for label, ok := range shown {
		if !ok {
			t.Errorf("%s: row %q never had the focus on screen", name, label)
		}
	}
	for _, w := range want {
		if !strings.Contains(values, w) {
			t.Errorf("%s: %s never came into view whole", name, w)
		}
	}
}

// A draft is read only as the person saw it: a change another program made, even one the editor has loaded
// since, ends the picker on the form before anything is read again.
func TestAPickerOfADraftReadsNothingAfterTheFileChanged(t *testing.T) {
	src := &listSource{list: pickPage(group("a"))}
	m, _ := toolsModel(t, listerRegistry(t), nil)
	m.svc = m.svc.WithTargetSource(src.targetSource())
	openSectionByName(t, m, sectionConnections)
	pressNew(t, m)
	openTargetList(t, m)
	press(t, m, "n")
	openPicker(t, m)
	other, err := m.store.Load()
	mustNoError(t, err)
	service := other.Services["wiki"]
	service.BaseURL = "https://other.example.invalid"
	mustNoError(t, other.SetService("wiki", service))
	mustNoError(t, m.store.Save(other))
	mustNoError(t, m.reloadConfig())
	reads := len(src.reqs)
	pump(t, m, "R")
	if len(src.reqs) != reads || m.targetPick != nil || m.screen != screenForm ||
		!strings.Contains(m.fail, "changed outside this editor") {
		t.Errorf("reads %d after %d, picker %v, screen %v, fail %q", len(src.reqs), reads, m.targetPick != nil,
			m.screen, m.fail)
	}
}

// The target list alone saves too, so a conflict there goes back to the form that names the addresses.
func TestAConflictOnTheTargetListGoesToTheForm(t *testing.T) {
	m := pickerModel(t, &listSource{list: pickPage(group("a"))})
	press(t, m, "esc")
	if m.screen != screenTargets || m.targetPick != nil {
		t.Fatalf("screen %v, picker %v, want the target list alone", m.screen, m.targetPick != nil)
	}
	if !m.conflicted(&config.ConflictError{Path: m.svc.Path()}) || m.screen != screenForm {
		t.Errorf("screen %v, want the form", m.screen)
	}
}

// One certificate confirmed for both addresses, and only one renews it: nothing is replaced, yet it is said.
func TestOwnDeviceWarnsWhenOneAddressLeavesTheSharedCertificate(t *testing.T) {
	d := mailDevices{newOwnDevice(t, nil), newOwnDevice(t, nil)}
	d.send.cert.Store(d.receive.cert.Load())
	w := mailDeviceWorld(t, d)
	pump(t, w.m, "t", "y")
	if w.m.device != nil || w.m.testClass != provider.ClassOK {
		t.Fatalf("after the shared certificate: question %q, test %q, fail %q", askedText(w.m), w.m.testClass, w.m.fail)
	}
	d.receive.renew(t, nil)
	// The result of the first test stands until it is closed.
	pump(t, w.m, "enter", "t")
	asked := strings.Join(strings.Fields(askedText(w.m)), " ")
	if w.m.device == nil || !strings.Contains(asked, "already trusts a certificate") ||
		!strings.Contains(asked, strings.TrimPrefix(d.receive.URL, "https://")) {
		t.Errorf("the question does not warn: %q, fail %q", asked, w.m.fail)
	}
}

// draftListModel is an editor on the target list of a new connection, which is read as a draft.
func draftListModel(t *testing.T) (*Model, *listSource) {
	t.Helper()
	src := &listSource{list: pickPage(group("a"))}
	m, _ := toolsModel(t, listerRegistry(t), nil)
	m.svc = m.svc.WithTargetSource(src.targetSource())
	openSectionByName(t, m, sectionConnections)
	pressNew(t, m)
	openTargetList(t, m)
	press(t, m, "n")
	return m, src
}

// changeWiki moves the service of the draft to another address, as another program would.
func changeWiki(t *testing.T, m *Model) {
	t.Helper()
	other, err := m.store.Load()
	mustNoError(t, err)
	service := other.Services["wiki"]
	service.BaseURL = "https://other.example.invalid"
	mustNoError(t, other.SetService("wiki", service))
	mustNoError(t, m.store.Save(other))
}

// openPickerAfterChange opens the picker where the list was opened before the file changed: nothing is read.
func openPickerAfterChange(t *testing.T, m *Model, src *listSource) {
	t.Helper()
	pickRow(t, m, "from the provider's list")
	pump(t, m, "enter")
	if len(src.reqs) != 0 || m.targetPick != nil || m.screen != screenForm {
		t.Errorf("reads %d, picker %v, screen %v, fail %q", len(src.reqs), m.targetPick != nil, m.screen, m.fail)
	}
}

func TestAPickerOpenedAfterAReloadReadsNothing(t *testing.T) {
	m, src := draftListModel(t)
	changeWiki(t, m)
	mustNoError(t, m.reloadConfig())
	openPickerAfterChange(t, m, src)
}

// The conflict arrives under the leave question, which then goes back to the target list.
func TestAConflictUnderTheLeaveQuestionReadsNothingLater(t *testing.T) {
	m, src := draftListModel(t)
	changeWiki(t, m)
	m.askLeave(false)
	m.conflicted(&config.ConflictError{Path: m.svc.Path()})
	press(t, m, "esc")
	if m.screen != screenTargets {
		t.Fatalf("screen %v, want the target list again", m.screen)
	}
	openPickerAfterChange(t, m, src)
}

func TestSavingFromATargetListOpenedBeforeAReloadSavesNothing(t *testing.T) {
	m := pickerModel(t, &listSource{list: pickPage(group("a"))})
	press(t, m, "esc")
	m.targetList.all = []string{"g/a"}
	changeWiki(t, m)
	mustNoError(t, m.reloadConfig())
	pump(t, m, "ctrl+s")
	cfg, err := m.store.Load()
	mustNoError(t, err)
	if len(cfg.Connections["lst"].TargetValues()) != 0 || m.screen != screenForm ||
		!strings.Contains(m.fail, "changed outside this editor") {
		t.Errorf("targets %v, screen %v, fail %q", cfg.Connections["lst"].TargetValues(), m.screen, m.fail)
	}
}

// The path list and the file list are the same screen, reached from the connection form.
func TestSavingFromAPathListOpenedBeforeAReloadSavesNothing(t *testing.T) {
	for _, label := range []string{pathsLabel, filesReadLabel} {
		m, _, _ := filesModel(t, config.LocalFilesSupport{Read: true}, nil)
		openSectionByName(t, m, sectionConnections)
		pressNew(t, m)
		focusField(t, m, "name")
		clearField(t, m)
		typeText(t, m, "fresh")
		focusField(t, m, label)
		press(t, m, "enter")
		dir := t.TempDir()
		addPath(t, m, dir)
		changeWiki(t, m)
		mustNoError(t, m.reloadConfig())
		pump(t, m, "ctrl+s")
		cfg, err := m.store.Load()
		mustNoError(t, err)
		if len(cfg.Connections) != 0 || m.screen != screenForm || !strings.Contains(m.fail, "changed outside this editor") {
			t.Errorf("%s: saved %v, screen %v, fail %q", label, cfg.Connections, m.screen, m.fail)
		}
		if got := m.field(label).entries; !slices.Equal(got, []string{dir}) {
			t.Errorf("%s holds %v, want the entered path", label, got)
		}
	}
}

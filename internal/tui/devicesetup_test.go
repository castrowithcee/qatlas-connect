package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// deviceLister lists targets of a service only where it trusts the certificate of device.
func deviceLister(device *ownDevice) manage.TargetSource {
	list := &listSource{list: func(config.TargetListRequest) (config.TargetPage, error) {
		return config.TargetPage{Entries: []config.TargetEntry{group("a")}}, nil
	}}
	source := list.targetSource()
	read := source.List
	source.List = func(ctx context.Context, resolved *config.Resolved, r *secret.Resolver,
		req config.TargetListRequest) (config.TargetPage, error) {
		if resolved.CACertificates != device.pem() {
			return config.TargetPage{}, &provider.Error{Class: provider.ClassTLS}
		}
		return read(ctx, resolved, r, req)
	}
	return source
}

// scopeWorld is the guided setup on its scope step. The credential "reader" exists in an encrypted vault; the
// service is new at address, or the saved service "nas".
func scopeWorld(t *testing.T, device *ownDevice, address string, saved bool) certWorld {
	t.Helper()
	settleAtOnce(t)
	dir := filepath.Join(t.TempDir(), "qconnect")
	store := config.NewStore(filepath.Join(dir, "config.yaml"), listerRegistry(t))
	cfg := store.New()
	if saved {
		mustNoError(t, cfg.SetService("nas", config.Service{Provider: "lister", BaseURL: address}))
	}
	mustNoError(t, cfg.SetCredential("reader", config.Credential{Provider: "lister", Type: config.CredentialTypeVault}))
	mustNoError(t, store.Save(cfg))
	secrets, _ := newVaultResolver(t, dir)
	mustNoError(t, secrets.SetVault("reader", "token", "synthetic-token",
		func(string) (string, error) { return certTrustPassphrase, nil }))
	m := openApprovalModel(t, store, dir)
	m.svc = m.svc.WithTargetSource(deviceLister(device))
	m.tester = logged(deviceTester(store, dir))

	m.screen = screenNav
	press(t, m, "g", "enter")
	if !saved {
		press(t, m, "tab")
		typeText(t, m, "nas")
		press(t, m, "tab")
		typeText(t, m, address)
	}
	press(t, m, "ctrl+s", "ctrl+s")
	if m.wizard == nil || m.wizard.step != stepScope {
		t.Fatalf("setup = %+v, fail %q, want its scope", m.wizard, m.fail)
	}
	return certWorld{m: m, store: store, dir: dir}
}

// setupWorld is scopeWorld on the target picker, whose read of the device failed.
func setupWorld(t *testing.T, device *ownDevice, address string, saved bool) certWorld {
	t.Helper()
	w := scopeWorld(t, device, address, saved)
	openTargetList(t, w.m)
	press(t, w.m, "n")
	openPicker(t, w.m)
	unlockWithAdminPassphrase(t, w.m, certTrustPassphrase)
	return w
}

// The first test of a connection that was just set up leads to the question, and the yes to a working
// connection without another step.
func TestOwnDeviceAfterTheSetup(t *testing.T) {
	device := newOwnDevice(t, nil)
	w := scopeWorld(t, device, device.URL, false)
	focusField(t, w.m, targetsLabel)
	openTargetList(t, w.m)
	addTarget(t, w.m, "g/a")
	pump(t, w.m, "esc", "ctrl+s", "ctrl+s", "ctrl+s")
	unlockWithAdminPassphrase(t, w.m, certTrustPassphrase)
	if w.m.wizard.saved != "lister" {
		t.Fatalf("the setup is not saved: step %v, screen %v, fail %q", w.m.wizard.step, w.m.screen, w.m.fail)
	}
	pump(t, w.m, "t")
	if w.m.device == nil || device.requests.Load() != 0 {
		t.Fatalf("question %v, %d requests, fail %q", w.m.device, device.requests.Load(), w.m.fail)
	}
	pump(t, w.m, "y")
	cfg, err := w.store.Load()
	mustNoError(t, err)
	if w.m.testClass != provider.ClassOK || cfg.Services["nas"].CACertificates != device.pem() ||
		!isApproved(t, w.dir, certTrustPassphrase, cfg, "lister") {
		t.Errorf("test = %q, fail %q, service %+v", w.m.testClass, w.m.fail, cfg.Services["nas"])
	}
}

// A device that is not trusted yet leads to the question already while its connection is being set up. After
// the yes the targets are listed, the saved connection is approved without a second step, and its test
// succeeds. A service that is not saved yet is written with the setup only.
func TestOwnDeviceDuringTheSetup(t *testing.T) {
	for _, saved := range []bool{false, true} {
		device := newOwnDevice(t, nil)
		w := setupWorld(t, device, device.URL, saved)
		if w.m.device == nil || !strings.Contains(askedText(w.m), "Is this your own device?") {
			t.Fatalf("saved %v: no question: %q", saved, w.m.targetPick.top().err)
		}
		pump(t, w.m, "y")
		if w.m.targetPick == nil || len(w.m.targetPick.top().entries) != 1 {
			t.Fatalf("saved %v: the targets are not listed, fail %q", saved, w.m.fail)
		}
		if cfg, err := w.store.Load(); err != nil || (cfg.Services["nas"].CACertificates != "") != saved {
			t.Errorf("saved %v: the file holds %+v, %v before the setup is saved", saved, cfg.Services["nas"], err)
		}
		pump(t, w.m, "enter", "esc", "ctrl+s", "ctrl+s", "ctrl+s")
		if w.m.wizard.saved != "lister" {
			t.Fatalf("saved %v: the setup is not saved: step %v, screen %v, fail %q", saved, w.m.wizard.step, w.m.screen, w.m.fail)
		}
		cfg, err := w.store.Load()
		mustNoError(t, err)
		if cfg.Services["nas"].CACertificates != device.pem() || !isApproved(t, w.dir, certTrustPassphrase, cfg, "lister") {
			t.Errorf("saved %v: service %+v, status %q, want the certificate and the approval", saved, cfg.Services["nas"], w.m.said())
		}
		pump(t, w.m, "t")
		if w.m.testClass != provider.ClassOK || w.m.device != nil {
			t.Errorf("saved %v: test = %q, fail %q", saved, w.m.testClass, w.m.fail)
		}
	}
}

// The yes counts for the address it was given for: with another one typed afterwards the setup saves no
// certificate. Cancelling it leaves the reason in the picker.
func TestOwnDeviceDuringTheSetupCountsForItsAddress(t *testing.T) {
	device := newOwnDevice(t, nil)
	w := setupWorld(t, device, device.URL, false)
	pump(t, w.m, "enter")
	if lv := w.m.targetPick.top(); w.m.device != nil || len(lv.entries) != 0 || lv.err == "" {
		t.Fatalf("after cancel: question %v, level %+v", w.m.device, lv)
	}
	pump(t, w.m, "R", "y")
	if len(w.m.targetPick.top().entries) != 1 {
		t.Fatalf("the repeated read did not lead to the list: %q", w.m.targetPick.top().err)
	}
	draft, _, _ := w.m.setupDraft(stepCredential)
	trusted, err := manage.BuildConnectionCandidate(w.m.cfg, draft, manage.StageCredential)
	mustNoError(t, err)
	draft.BaseURL = "https://127.0.0.2"
	moved, err := manage.BuildConnectionCandidate(w.m.cfg, draft, manage.StageCredential)
	mustNoError(t, err)
	if trusted.Config.Services["nas"].CACertificates != device.pem() || moved.Config.Services["nas"].CACertificates != "" {
		t.Errorf("certificates %q and %q, want them for the shown address only",
			trusted.Config.Services["nas"].CACertificates, moved.Config.Services["nas"].CACertificates)
	}
}

// A late answer for a picker that is closed asks nothing.
func TestALatePickAnswerAsksNothing(t *testing.T) {
	device := newOwnDevice(t, nil)
	w := setupWorld(t, device, device.URL, false)
	pump(t, w.m, "enter")
	_, cmd := w.m.Update(keyMsg("R"))
	press(t, w.m, "esc")
	deliver(w.m, cmd)
	if w.m.targetPick != nil || w.m.device != nil || askedText(w.m) != "" {
		t.Errorf("picker %v, question %v, want neither", w.m.targetPick, w.m.device)
	}
}

// Letters typed into the search of the picker while it reads answer no question.
func TestTypedLettersInThePickerDoNotTrustADevice(t *testing.T) {
	device := newOwnDevice(t, nil)
	w := setupWorld(t, device, device.URL, true)
	if w.m.device != nil {
		pump(t, w.m, "esc")
	}
	_, cmd := w.m.Update(keyMsg("R"))
	press(t, w.m, "/", "m")
	deliver(w.m, cmd)
	if w.m.device != nil {
		t.Error("the question opened over the search")
	}
	pump(t, w.m, "y")
	cfg, err := w.store.Load()
	mustNoError(t, err)
	if cfg.Services["nas"].CACertificates != "" || device.requests.Load() != 0 {
		t.Error("a typed letter trusted the device")
	}
}

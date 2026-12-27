package tui

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/manage/managetest"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

const certTrustPassphrase = "correct horse battery staple"

// devicePEM is a certificate of its own that names issuer.
func devicePEM(t *testing.T, issuer string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	mustNoError(t, err)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: issuer},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	mustNoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// certWorld is an editor over an approved connection ("personal") of the service "wiki", which trusts certs.
type certWorld struct {
	m     *Model
	store *config.Store
	dir   string
}

func newCertWorld(t *testing.T, certs string) certWorld {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qconnect")
	store, cfg, v := newApprovalFixture(t, dir, certTrustPassphrase)
	service := cfg.Services["wiki"]
	service.CACertificates = certs
	mustNoError(t, cfg.SetService("wiki", service))
	mustNoError(t, store.Save(cfg))
	if _, err := approval.Approve(cfg, v, nil); err != nil {
		t.Fatal(err)
	}
	return certWorld{m: openApprovalModel(t, store, dir), store: store, dir: dir}
}

// pasteCerts puts certs into the certificates row of the open service form.
func (w certWorld) pasteCerts(t *testing.T, certs string) {
	t.Helper()
	focusField(t, w.m, certsLabel)
	press(t, w.m, "enter")
	w.m.Update(tea.PasteMsg{Content: certs})
	press(t, w.m, "enter")
	if w.m.screen != screenForm || w.m.fail != "" {
		t.Fatalf("screen %v, fail %q, want the form with the certificates", w.m.screen, w.m.fail)
	}
}

// saved is the configuration in the file, and whether the connection is approved as it stands there.
func (w certWorld) saved(t *testing.T) (*config.Config, bool) {
	t.Helper()
	cfg, err := w.store.Load()
	mustNoError(t, err)
	return cfg, isApproved(t, w.dir, certTrustPassphrase, cfg, "personal")
}

// Saving entered certificates asks once, with the address and the issuer. Enter cancels, which changes
// nothing; a yes saves and approves in one step.
func TestSavingCertificatesAsksAndApproves(t *testing.T) {
	w := newCertWorld(t, "")
	certs := devicePEM(t, "my-nas")
	openEntryForm(t, w.m, sectionServices, "wiki")
	w.pasteCerts(t, certs)
	press(t, w.m, "ctrl+s")
	unlockWithAdminPassphrase(t, w.m, certTrustPassphrase)

	if w.m.screen != screenCertTrust {
		t.Fatalf("screen = %v, status %q, want the question", w.m.screen, w.m.said())
	}
	view := w.m.View().Content
	for _, want := range []string{"https://wiki.example.invalid", "my-nas", "SHA-256", "personal"} {
		if !strings.Contains(view, want) {
			t.Errorf("the question lacks %q:\n%s", want, view)
		}
	}
	before, _ := w.saved(t)
	pump(t, w.m, "enter")
	cfg, approved := w.saved(t)
	if w.m.screen != screenForm || cfg.Services["wiki"].CACertificates != before.Services["wiki"].CACertificates || !approved {
		t.Fatalf("after cancel: screen %v, certificates %q, approved %v, want nothing changed", w.m.screen,
			cfg.Services["wiki"].CACertificates, approved)
	}
	if w.m.certsText() != certs {
		t.Error("the form lost the typed certificates")
	}

	pump(t, w.m, "ctrl+s")
	pump(t, w.m, "y")
	if cfg, approved = w.saved(t); cfg.Services["wiki"].CACertificates != certs || !approved {
		t.Errorf("after yes: certificates %q, approved %v, status %q, fail %q", cfg.Services["wiki"].CACertificates,
			approved, w.m.said(), w.m.fail)
	}
}

// Every way to change what a service trusts through its form asks first, with the new address: an address
// typed beside the certificates, and an address change that keeps them.
func TestSavingAnotherAddressAsksForTheCertificates(t *testing.T) {
	certs := devicePEM(t, "my-nas")
	for _, start := range []string{"", certs} {
		w := newCertWorld(t, start)
		openEntryForm(t, w.m, sectionServices, "wiki")
		if start == "" {
			w.pasteCerts(t, certs)
		}
		focusField(t, w.m, "base url")
		clearField(t, w.m)
		typeText(t, w.m, "https://nas.example.invalid")
		press(t, w.m, "ctrl+s")
		unlockWithAdminPassphrase(t, w.m, certTrustPassphrase)
		if w.m.screen != screenCertTrust || w.m.certTrust.Address != "https://nas.example.invalid" {
			t.Fatalf("screen %v, question %+v, want the new address", w.m.screen, w.m.certTrust)
		}
		pump(t, w.m, "y")
		if cfg, approved := w.saved(t); cfg.Services["wiki"].BaseURL != "https://nas.example.invalid" || !approved {
			t.Errorf("after yes: %+v, approved %v", cfg.Services["wiki"], approved)
		}
	}
}

// A connection open for another reason stays open; one open only through this save is approved.
func TestCertificateConsentLeavesOtherOpenConnections(t *testing.T) {
	w := newCertWorld(t, "")
	cfg := w.m.cfg.Clone()
	mustNoError(t, cfg.SetConnection("fresh", config.Connection{Service: "wiki", Credential: "reader",
		Effects: []config.Effect{config.EffectRead}}))
	mustNoError(t, w.store.Save(cfg))
	mustNoError(t, w.m.reloadConfig())

	openEntryForm(t, w.m, sectionServices, "wiki")
	w.pasteCerts(t, devicePEM(t, "my-nas"))
	press(t, w.m, "ctrl+s")
	unlockWithAdminPassphrase(t, w.m, certTrustPassphrase)
	if got := w.m.certTrust.Connections; len(got) != 1 || got[0] != "personal" {
		t.Fatalf("the question names %v, want personal only", got)
	}
	pump(t, w.m, "y")
	saved, approved := w.saved(t)
	if !approved || isApproved(t, w.dir, certTrustPassphrase, saved, "fresh") {
		t.Errorf("personal approved %v; want it approved and fresh still open", approved)
	}
}

// Removing the certificates asks nothing and approves nothing: the status names where to approve.
func TestRemovingCertificatesStaysOpen(t *testing.T) {
	w := newCertWorld(t, devicePEM(t, "my-nas"))
	openEntryForm(t, w.m, sectionServices, "wiki")
	focusField(t, w.m, certsLabel)
	press(t, w.m, "d", "ctrl+s")
	unlockWithAdminPassphrase(t, w.m, certTrustPassphrase)
	cfg, approved := w.saved(t)
	if cfg.Services["wiki"].CACertificates != "" || approved || !strings.Contains(w.m.said(), "Approvals") {
		t.Errorf("certificates %q, approved %v, status %q, want them removed and the connection open",
			cfg.Services["wiki"].CACertificates, approved, w.m.said())
	}
}

// With a changed name the question comes first, so cancelling it leaves the name alone too.
func TestRenamingWithCertificatesAsksFirst(t *testing.T) {
	w := newCertWorld(t, "")
	certs := devicePEM(t, "my-nas")
	openEntryForm(t, w.m, sectionServices, "wiki")
	w.pasteCerts(t, certs)
	focusField(t, w.m, "name")
	clearField(t, w.m)
	typeText(t, w.m, "nas")
	press(t, w.m, "ctrl+s")
	unlockWithAdminPassphrase(t, w.m, certTrustPassphrase)
	pump(t, w.m, "esc")
	if cfg, approved := w.saved(t); cfg.Services["wiki"].Provider == "" || !approved {
		t.Fatal("cancelling the question renamed the service or opened its connection")
	}
	pump(t, w.m, "ctrl+s", "y")
	if w.m.screen != screenRename {
		t.Fatalf("screen = %v, fail %q, want the dry run of the rename", w.m.screen, w.m.fail)
	}
	pump(t, w.m, "y")
	if cfg, approved := w.saved(t); cfg.Services["nas"].CACertificates != certs || !approved {
		t.Errorf("after the rename: %+v, approved %v, status %q", cfg.Services, approved, w.m.said())
	}
}

// A configuration another program changed while the question stood is not overwritten, and nothing is
// approved: the next save asks again.
func TestCertificateConsentEndsWithAConflict(t *testing.T) {
	w := newCertWorld(t, "")
	openEntryForm(t, w.m, sectionServices, "wiki")
	w.pasteCerts(t, devicePEM(t, "my-nas"))
	press(t, w.m, "ctrl+s")
	unlockWithAdminPassphrase(t, w.m, certTrustPassphrase)

	other := w.m.cfg.Clone()
	service := other.Services["wiki"]
	service.CACertificates = devicePEM(t, "someone-else")
	mustNoError(t, other.SetService("wiki", service))
	mustNoError(t, w.store.Save(other))
	pump(t, w.m, "y")
	cfg, approved := w.saved(t)
	if cfg.Services["wiki"].CACertificates != service.CACertificates || approved || w.m.fail == "" {
		t.Fatalf("approved %v, fail %q, want the conflict reported and nothing approved", approved, w.m.fail)
	}
	pump(t, w.m, "ctrl+s")
	if w.m.screen != screenCertTrust {
		t.Errorf("screen = %v, want the question again", w.m.screen)
	}
}

// Saving on the way out of the form asks as ctrl+s does.
func TestSaveAndLeaveAsksForCertificates(t *testing.T) {
	w := newCertWorld(t, "")
	openEntryForm(t, w.m, sectionServices, "wiki")
	w.pasteCerts(t, devicePEM(t, "my-nas"))
	press(t, w.m, "esc", "ctrl+s")
	unlockWithAdminPassphrase(t, w.m, certTrustPassphrase)
	if w.m.screen != screenCertTrust {
		t.Fatalf("screen = %v, want the question", w.m.screen)
	}
	pump(t, w.m, "y")
	if _, approved := w.saved(t); !approved || w.m.screen != screenList {
		t.Errorf("approved %v, screen %v, want the approved connection and the list", approved, w.m.screen)
	}
}

// A certificate set elsewhere stands in the Approvals section as a sentence with the address and the issuer,
// in both languages, and its name cannot change the screen.
func TestApprovalNamesAddressAndIssuer(t *testing.T) {
	w := newCertWorld(t, "")
	cfg := w.m.cfg.Clone()
	service := cfg.Services["wiki"]
	service.CACertificates = devicePEM(t, "my-nas\u202e\x1b[2J")
	mustNoError(t, cfg.SetService("wiki", service))
	mustNoError(t, w.store.Save(cfg))
	mustNoError(t, w.m.reloadConfig())
	if _, err := w.m.secrets.Vault().Unlock(certTrustPassphrase); err != nil {
		t.Fatal(err)
	}
	change, ok := w.m.approvalChange("personal")
	if !ok {
		t.Fatal("the connection is not open")
	}
	w.m.openApproveAll()
	for lang, want := range map[i18n.Lang]string{i18n.English: "is also trusted with a certificate", i18n.German: "gilt zusätzlich ein Zertifikat"} {
		useLanguage(t, lang)
		text := strings.Join(approvalDetailRows(change), "\n")
		for _, part := range []string{want, "https://wiki.example.invalid", "CN=my-nas??[2J", change.After.CACertificates[0]} {
			if !strings.Contains(text, part) {
				t.Errorf("%s: the approval lacks %q:\n%s", lang, part, text)
			}
		}
		if line := w.m.approveAllAsk().details; len(line) != 1 || !strings.Contains(line[0].Text, want) ||
			!strings.Contains(line[0].Text, "CN=my-nas") {
			t.Errorf("%s: approving all names no certificate: %v", lang, line)
		}
	}
}

// A service without a connection asks too, also a new one, since the first connection would stay open
// otherwise: after the yes it is approved by its own save.
func TestCertificatesOfAServiceWithoutConnectionsAreAsked(t *testing.T) {
	w := newCertWorld(t, "")
	certs := devicePEM(t, "my-nas")
	openSectionByName(t, w.m, sectionServices)
	pressNew(t, w.m)
	focusField(t, w.m, "name")
	typeText(t, w.m, "nas")
	focusField(t, w.m, "base url")
	clearField(t, w.m)
	typeText(t, w.m, "https://nas.example.invalid")
	w.pasteCerts(t, certs)
	press(t, w.m, "ctrl+s")
	unlockWithAdminPassphrase(t, w.m, certTrustPassphrase)
	if w.m.screen != screenCertTrust || !strings.Contains(strings.Join(strings.Fields(askedText(w.m)), " "), "connections you set up next") {
		t.Fatalf("screen %v, question:\n%s", w.m.screen, askedText(w.m))
	}
	pump(t, w.m, "y")
	before := manage.SnapshotApprovals(w.m.secrets.Vault(), w.m.cfg)
	cfg := w.m.cfg.Clone()
	mustNoError(t, cfg.SetConnection("first", config.Connection{Service: "nas", Credential: "reader",
		Effects: []config.Effect{config.EffectRead}}))
	mustNoError(t, w.store.Save(cfg))
	mustNoError(t, w.m.reloadConfig())
	deliver(w.m, w.m.autoApprove(managetest.Proof(t), before, "first"))
	saved, _ := w.saved(t)
	if saved.Services["nas"].CACertificates != certs || !isApproved(t, w.dir, certTrustPassphrase, saved, "first") {
		t.Errorf("service %+v, status %q, want the first connection approved", saved.Services["nas"], w.m.said())
	}
}

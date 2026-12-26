package tui

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

const deviceCanary = "synthetic-device-secret"

// ownDevice is an HTTPS server on loopback with a certificate it issued itself.
type ownDevice struct {
	*httptest.Server
	cert     atomic.Pointer[tls.Certificate]
	requests atomic.Int32
}

func newOwnDevice(t *testing.T, change func(*x509.Certificate)) *ownDevice {
	t.Helper()
	d := &ownDevice{}
	d.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		d.requests.Add(1)
		if r.Header.Get("Authorization") != deviceCanary {
			t.Error("a request came without the secret")
		}
	}))
	d.TLS = &tls.Config{GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
		return &tls.Config{Certificates: []tls.Certificate{*d.cert.Load()}}, nil
	}}
	d.renew(t, change)
	d.StartTLS()
	t.Cleanup(d.Close)
	return d
}

// renew gives the device a certificate of its own for 127.0.0.1, changed by change.
func (d *ownDevice) renew(t *testing.T, change func(*x509.Certificate)) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	mustNoError(t, err)
	template := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "my-nas"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	if change != nil {
		change(template)
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	mustNoError(t, err)
	d.cert.Store(&tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key})
	if d.Listener != nil {
		d.CloseClientConnections()
	}
}

func (d *ownDevice) pem() string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: d.cert.Load().Certificate[0]}))
}

// deviceTester sends the secret to the service as a provider does: only for an approved connection, trusting
// what a secret of an encrypted vault trusts.
func deviceTester(store *config.Store, dir string) classTester {
	return func(ctx context.Context, name string) (provider.Class, error) {
		cfg, err := store.Load()
		if err != nil {
			return "", err
		}
		resolved, err := cfg.Resolve(name, "")
		if err != nil {
			return "", err
		}
		if v := vault.New(dir); resolved.Secrets.Type == config.CredentialTypeVault {
			if _, err := v.Unlock(certTrustPassphrase); err != nil {
				return "", err
			}
			if err := v.CheckApproval(secret.ScopeOf(resolved)); err != nil {
				return "", err
			}
		}
		req, err := http.NewRequestWithContext(secret.ForConnection(ctx, resolved), http.MethodGet, resolved.BaseURL, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("Authorization", deviceCanary)
		resp, err := provider.NoRedirectClient(5*time.Second, nil, provider.Trust{Sealed: true}).Do(req)
		if err != nil {
			return provider.Transport("test", "the server", err).Class, nil
		}
		return provider.ClassOK, resp.Body.Close()
	}
}

// deviceWorld is an editor on the connections list, over the approved connection "personal" of the service
// "wiki" at address, which trusts certs. The vault is encrypted and unlocked, and the admin session is open.
func deviceWorld(t *testing.T, address, certs string) certWorld {
	t.Helper()
	settleAtOnce(t)
	dir := filepath.Join(t.TempDir(), "qconnect")
	store, cfg, v := newApprovalFixture(t, dir, certTrustPassphrase)
	service := cfg.Services["wiki"]
	service.BaseURL, service.CACertificates = address, certs
	mustNoError(t, cfg.SetService("wiki", service))
	mustNoError(t, store.Save(cfg))
	if _, err := approval.Approve(cfg, v, nil); err != nil {
		t.Fatal(err)
	}
	m := openApprovalModel(t, store, dir)
	m.tester = logged(deviceTester(store, dir))
	m.requireAdmin(func(manage.AdminProof) tea.Cmd { return nil })
	unlockWithAdminPassphrase(t, m, certTrustPassphrase)
	openSectionByName(t, m, sectionConnections)
	return certWorld{m: m, store: store, dir: dir}
}

// unchanged fails the test unless the saved service still trusts certs and the connection is approved.
func (w certWorld) unchanged(t *testing.T, certs string) {
	t.Helper()
	if cfg, approved := w.saved(t); cfg.Services["wiki"].CACertificates != certs || !approved {
		t.Errorf("certificates %q, approved %v, want nothing changed", cfg.Services["wiki"].CACertificates, approved)
	}
}

// A device nobody trusts yet leads from the failed test to the question. Enter cancels and changes nothing; a
// yes saves exactly the shown certificate, approves and repeats the test, which then succeeds. Until then the
// device gets no request.
func TestOwnDeviceIsTrustedWithOneQuestion(t *testing.T) {
	device := newOwnDevice(t, nil)
	w := deviceWorld(t, device.URL, "")
	address := strings.TrimPrefix(device.URL, "https://")
	pump(t, w.m, "t")
	text := askedText(w.m)
	for _, want := range []string{"Is this your own device?", address, "certificate it issued itself"} {
		if !strings.Contains(text, want) {
			t.Errorf("the question lacks %q:\n%s", want, text)
		}
	}
	if screen := ansi.Strip(w.m.render()); !strings.Contains(screen, "yes, my device") || !strings.Contains(screen, "cancel") {
		t.Errorf("the question lacks its answers:\n%s", screen)
	}
	if strings.Contains(text, "SHA-256") || strings.Contains(text, "my-nas") {
		t.Errorf("the question shows the certificate before the details are opened:\n%s", text)
	}
	pump(t, w.m, "i")
	if text = askedText(w.m); !strings.Contains(text, "SHA-256") || !strings.Contains(text, "my-nas") {
		t.Errorf("the details lack the certificate:\n%s", text)
	}
	pump(t, w.m, "enter")
	if w.m.device != nil || device.requests.Load() != 0 {
		t.Fatalf("after enter: question %v, %d requests", w.m.device, device.requests.Load())
	}
	w.unchanged(t, "")

	pump(t, w.m, "t", "y")
	if cfg, approved := w.saved(t); cfg.Services["wiki"].CACertificates != device.pem() || !approved {
		t.Fatalf("after yes: certificates %q, approved %v, fail %q", cfg.Services["wiki"].CACertificates, approved, w.m.fail)
	}
	if w.m.testClass != provider.ClassOK || device.requests.Load() != 1 {
		t.Errorf("test = %q, fail %q, %d requests, want the repeated test to succeed", w.m.testClass, w.m.fail,
			device.requests.Load())
	}
}

// Another certificate than the trusted one is refused, and the question says first that it changed. A yes
// replaces the old one, a hand-entered one of a private CA included.
func TestOwnDeviceWithAChangedCertificate(t *testing.T) {
	device := newOwnDevice(t, nil)
	for what, old := range map[string]string{"its own": device.pem(), "a private CA": devicePEM(t, "private-ca")} {
		w := deviceWorld(t, device.URL, old)
		device.renew(t, nil)
		before := device.requests.Load()
		pump(t, w.m, "t")
		text := strings.Join(strings.Fields(askedText(w.m)), " ")
		changed, question := strings.Index(text, "has changed"), strings.Index(text, "Is this your own device?")
		if changed < 0 || question < changed || device.requests.Load() != before {
			t.Fatalf("%s: %d requests, question:\n%s", what, device.requests.Load()-before, text)
		}
		w.unchanged(t, old)
		pump(t, w.m, "y")
		if cfg, approved := w.saved(t); cfg.Services["wiki"].CACertificates != device.pem() || !approved ||
			w.m.testClass != provider.ClassOK {
			t.Errorf("%s: after yes: approved %v, test %q, certificates %q", what, approved, w.m.testClass,
				cfg.Services["wiki"].CACertificates)
		}
	}
}

// The device shows another certificate between the question and the yes: only the shown one is saved, so the
// repeated test is refused and asks again.
func TestOwnDeviceCountsOnlyTheShownCertificate(t *testing.T) {
	device := newOwnDevice(t, nil)
	w := deviceWorld(t, device.URL, "")
	pump(t, w.m, "t")
	shown := device.pem()
	device.renew(t, nil)
	pump(t, w.m, "y")
	if cfg, _ := w.saved(t); cfg.Services["wiki"].CACertificates != shown || device.requests.Load() != 0 {
		t.Errorf("certificates %q, %d requests, want the shown one and no request", cfg.Services["wiki"].CACertificates,
			device.requests.Load())
	}
	if w.m.device == nil || !w.m.device.check.Changed {
		t.Errorf("question = %+v, want the changed certificate asked", w.m.device)
	}
}

// A certificate a yes could not help, and an address that is no own device, never lead to the question but
// to a sentence with the next step, in both languages.
func TestOwnDeviceIsNotAskedInVain(t *testing.T) {
	expired := newOwnDevice(t, func(c *x509.Certificate) { c.NotAfter = time.Now().Add(-time.Minute) })
	renamed := newOwnDevice(t, func(c *x509.Certificate) {
		c.IPAddresses, c.DNSNames = nil, []string{"nas.home.arpa"}
	})
	tests := map[string]struct {
		address string
		want    map[i18n.Lang]string
	}{
		"expired": {expired.URL, map[i18n.Lang]string{i18n.English: "Renew it on the device", i18n.German: "Erneuere es auf dem Gerät"}},
		"another name": {renamed.URL, map[i18n.Lang]string{i18n.English: "but to: nas.home.arpa",
			i18n.German: "sondern für: nas.home.arpa"}},
		"public": {"https://203.0.113.7", map[i18n.Lang]string{i18n.English: "no address of a device of your own",
			i18n.German: "keine Adresse eines eigenen Geräts"}},
	}
	for name, tt := range tests {
		for lang, want := range tt.want {
			t.Run(name+" "+string(lang), func(t *testing.T) {
				useLanguage(t, lang)
				w := deviceWorld(t, tt.address, "")
				w.m.tester = logged(func(context.Context, string) (provider.Class, error) { return provider.ClassTLS, nil })
				pump(t, w.m, "t")
				text := strings.Join(strings.Fields(askedText(w.m)), " ")
				if w.m.device != nil || !strings.Contains(text, want) {
					t.Errorf("question %v, result lacks %q:\n%s", w.m.device, want, text)
				}
				pump(t, w.m, "y", "enter")
				w.unchanged(t, "")
			})
		}
	}
}

// The preset address of a provider is never asked about, even where it answers on this computer.
func TestOwnDeviceIsNotThePresetAddress(t *testing.T) {
	device := newOwnDevice(t, nil)
	reg := capability.NewRegistry()
	mustNoError(t, reg.RegisterProvider(config.ProviderMetadata{ID: "preset", Name: "Preset", DefaultBaseURL: device.URL}, nil))
	store := config.NewStore(filepath.Join(t.TempDir(), "config.yaml"), reg)
	cfg := store.New()
	mustNoError(t, cfg.SetService("wiki", config.Service{Provider: "preset"}))
	mustNoError(t, cfg.SetCredential("reader", config.Credential{Provider: "preset", Type: config.CredentialTypeKeyring}))
	mustNoError(t, cfg.SetConnection("personal", config.Connection{Service: "wiki", Credential: "reader"}))
	mustNoError(t, store.Save(cfg))
	m, err := buildModel(store, deviceTester(store, ""), nil, nil)
	mustNoError(t, err)
	openSectionByName(t, m, sectionConnections)
	pump(t, m, "t")
	if m.device != nil || !strings.Contains(m.testNote, "no address of a device of your own") || device.requests.Load() != 0 {
		t.Errorf("question %v, note %q", m.device, m.testNote)
	}
}

// Outside an encrypted vault there is nothing to approve, yet the device is as unreachable: the question
// comes there too, and a yes is enough.
func TestOwnDeviceWithoutAnEncryptedVault(t *testing.T) {
	settleAtOnce(t)
	device := newOwnDevice(t, nil)
	m := newTestableModel(t, nil, nil)
	cfg := m.cfg.Clone()
	service := cfg.Services["wiki"]
	service.BaseURL = device.URL
	mustNoError(t, cfg.SetService("wiki", service))
	mustNoError(t, m.store.Save(cfg))
	mustNoError(t, m.reloadConfig())
	m.tester = logged(deviceTester(m.store, ""))
	pump(t, m, "t")
	if m.device == nil {
		t.Fatalf("no question, fail %q, note %q", m.fail, m.testNote)
	}
	pump(t, m, "y")
	if m.testClass != provider.ClassOK || m.cfg.Services["wiki"].CACertificates != device.pem() {
		t.Errorf("test = %q, fail %q, want it to succeed", m.testClass, m.fail)
	}
}

// Another program changed the service while the question stood: nothing is saved or approved, and it is said.
func TestOwnDeviceEndsWithAConflict(t *testing.T) {
	device := newOwnDevice(t, nil)
	w := deviceWorld(t, device.URL, "")
	pump(t, w.m, "t")
	other := w.m.cfg.Clone()
	service := other.Services["wiki"]
	service.BaseURL = "https://127.0.0.2"
	mustNoError(t, other.SetService("wiki", service))
	mustNoError(t, w.store.Save(other))
	pump(t, w.m, "y")
	cfg, approved := w.saved(t)
	if cfg.Services["wiki"].CACertificates != "" || cfg.Services["wiki"].BaseURL != service.BaseURL || approved ||
		!strings.Contains(w.m.fail, "Nothing was saved") {
		t.Errorf("service %+v, approved %v, fail %q", cfg.Services["wiki"], approved, w.m.fail)
	}
}

// A conflict while the picker asks about the device leaves the picker, so nothing is read from an address that
// the person was not shown.
func TestAConflictClosesThePickerOfTheDeviceQuestion(t *testing.T) {
	settleAtOnce(t)
	device := newOwnDevice(t, nil)
	src := &listSource{list: func(config.TargetListRequest) (config.TargetPage, error) {
		return config.TargetPage{}, &provider.Error{Class: provider.ClassTLS, Op: "list", Message: "tls"}
	}}
	m := pickerModel(t, src)
	other := m.cfg.Clone()
	service := other.Services["wiki"]
	service.BaseURL = device.URL
	mustNoError(t, other.SetService("wiki", service))
	store := config.NewStore(m.svc.Path(), listerRegistry(t))
	mustNoError(t, store.Save(other))
	mustNoError(t, m.reloadConfig())
	openPicker(t, m)
	if m.device == nil {
		t.Fatalf("no question: fail %q\n%s", m.fail, screenOf(m))
	}
	service.BaseURL = "https://127.0.0.2"
	mustNoError(t, other.SetService("wiki", service))
	mustNoError(t, store.Save(other))
	pump(t, m, "y")
	reads := len(src.reqs)
	pump(t, m, "R")
	if m.targetPick != nil || m.screen != screenForm || len(src.reqs) != reads {
		t.Errorf("picker %v, screen %v, reads %d after %d", m.targetPick != nil, m.screen, len(src.reqs), reads)
	}
}

// Who left the test is not asked by a late answer, not even after coming back.
func TestALateAnswerAsksNothing(t *testing.T) {
	device := newOwnDevice(t, nil)
	w := deviceWorld(t, device.URL, "")
	_, cmd := w.m.Update(keyMsg("t"))
	press(t, w.m, "esc")
	w.m.Update(cmd())
	if w.m.device != nil || w.m.testClass != "" {
		t.Errorf("after the cancelled test: question %v, test %q", w.m.device, w.m.testClass)
	}
	_, cmd = w.m.Update(keyMsg("t"))
	press(t, w.m, "e")
	w.m.Update(cmd())
	if w.m.screen != screenForm || w.m.device != nil {
		t.Errorf("screen %v, question %v, want the form alone", w.m.screen, w.m.device)
	}
	press(t, w.m, "esc")
	if w.m.device != nil || askedText(w.m) != "" {
		t.Errorf("the question stands on the list: %v", w.m.device)
	}
}

// settleAtOnce lets the question take a yes as soon as it stands.
func settleAtOnce(t *testing.T) {
	t.Helper()
	settle := deviceSettle
	deviceSettle = 0
	t.Cleanup(func() { deviceSettle = settle })
}

// A letter typed for the screen below never answers: while the list is searched no question opens, and one that
// just opened takes no yes yet.
func TestTypedLettersDoNotTrustADevice(t *testing.T) {
	device := newOwnDevice(t, nil)
	w := deviceWorld(t, device.URL, "")
	_, cmd := w.m.Update(keyMsg("t"))
	press(t, w.m, "/", "m")
	w.m.Update(cmd())
	if w.m.device != nil || !strings.Contains(w.m.testNote, "Try again") {
		t.Errorf("question %v, note %q, want the note alone", w.m.device, w.m.testNote)
	}
	pump(t, w.m, "y")
	if saved, _ := w.saved(t); saved.Services["wiki"].CACertificates != "" || device.requests.Load() != 0 {
		t.Fatal("a typed letter trusted the device")
	}

	w = deviceWorld(t, device.URL, "")
	deviceSettle = time.Hour
	pump(t, w.m, "t", "y")
	if saved, _ := w.saved(t); w.m.device == nil || saved.Services["wiki"].CACertificates != "" {
		t.Errorf("question %v, saved %q, want it open and nothing saved", w.m.device, saved.Services["wiki"].CACertificates)
	}
	pump(t, w.m, "esc")
	if w.m.device != nil {
		t.Error("the question does not close at once")
	}
}

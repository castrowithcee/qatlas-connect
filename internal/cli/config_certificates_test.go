package cli

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

func certificatePEM(t *testing.T) string {
	t.Helper()
	server := httptest.NewTLSServer(http.NotFoundHandler())
	server.Close()
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
}

// openChanges returns the fields that keep each open connection of the fixture waiting for approval.
func openChanges(t *testing.T, dir string) map[string][]string {
	t.Helper()
	v := vault.New(dir)
	if _, err := v.Unlock("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	report, err := approval.Pending(loadConfig(t, dir), v)
	if err != nil {
		t.Fatal(err)
	}
	open := map[string][]string{}
	for _, change := range report.Open {
		for _, f := range change.Fields {
			open[change.Connection] = append(open[change.Connection], f.Field)
		}
	}
	return open
}

// Setting certificates saves them and leaves every connection of the service open: nothing approves them.
func TestConfigCertificatesSetLeavesConnectionsOpen(t *testing.T) {
	dir := renameVault(t)
	certs := certificatePEM(t)
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))

	code, stdout, stderr := runWithInput(t, &Options{}, certs, "config", "certificates", "set", "wiki", "-",
		"--config", configIn(dir))
	if code != exitOK || stderr != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "set 1 certificate(s) for service wiki") || !strings.Contains(stdout, "waiting for approval: wiki, wiki2") {
		t.Errorf("stdout = %q, want the count and the open connections", stdout)
	}
	if got := loadConfig(t, dir).Services["wiki"].CACertificates; got != certs {
		t.Errorf("saved certificates = %q, want %q", got, certs)
	}
	open := openChanges(t, dir)
	for _, name := range []string{"wiki", "wiki2"} {
		if len(open[name]) != 1 || open[name][0] != approval.FieldCACertificates {
			t.Errorf("open changes of %s = %v, want only the certificates", name, open[name])
		}
	}

	code, stdout, stderr = runWithInput(t, &Options{}, "", "config", "certificates", "show", "wiki", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stdout, "O=Acme Co") || stderr != "" {
		t.Errorf("show: exit %d, stdout %q, stderr %q, want the subject", code, stdout, stderr)
	}

	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	code, _, stderr = runWithInput(t, &Options{}, "", "config", "certificates", "remove", "wiki", "--config", configIn(dir))
	if code != exitOK || loadConfig(t, dir).Services["wiki"].CACertificates != "" {
		t.Errorf("remove: exit %d, stderr %q, certificates %q", code, stderr, loadConfig(t, dir).Services["wiki"].CACertificates)
	}
	if open := openChanges(t, dir); len(open) != 0 {
		t.Errorf("open changes after the removal = %v, want none: the first approval still holds", open)
	}
}

// Without a terminal nothing is read and nothing changes; text that is no certificate names the rule and
// never echoes the text.
func TestConfigCertificatesRefusals(t *testing.T) {
	dir := renameVault(t)
	before := mustRead(t, configIn(dir))

	withInteractive(t, false)
	code, _, stderr := runWithInput(t, &Options{}, certificatePEM(t), "config", "certificates", "set", "wiki", "-",
		"--config", configIn(dir))
	if code != exitUsage || !strings.Contains(stderr, "admin-required") {
		t.Errorf("no terminal: exit %d, stderr %q, want admin-required", code, stderr)
	}
	withInteractive(t, true)

	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	key := "-----BEGIN " + "PRIVATE KEY-----\nQUJDREVGR0g=\n-----END " + "PRIVATE KEY-----\n"
	file := filepath.Join(t.TempDir(), "key.pem")
	if err := os.WriteFile(file, []byte(key), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runWithInput(t, &Options{}, "", "config", "certificates", "set", "wiki", file,
		"--config", configIn(dir))
	if code != exitUsage || !strings.Contains(stderr, "private key") || strings.Contains(stdout+stderr, "QUJDREVGR0g") {
		t.Errorf("private key: exit %d, stderr %q, want a refusal without echo", code, stderr)
	}
	if after := mustRead(t, configIn(dir)); after != before {
		t.Error("a refused certificate changed the configuration")
	}
	if _, err := config.Load(configIn(dir), sharedRegistry()); err != nil {
		t.Fatal(err)
	}
}

// 'qconnect vault approve' names the address and the issuer of certificates it approves.
func TestVaultApproveNamesTheCertificates(t *testing.T) {
	dir := renameVault(t)
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	if code, _, stderr := runWithInput(t, &Options{}, certificatePEM(t), "config", "certificates", "set", "wiki", "-",
		"--config", configIn(dir)); code != exitOK {
		t.Fatalf("set: exit %d, stderr %q", code, stderr)
	}
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "approve", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stdout, "is trusted with extra certificates issued by: O=Acme Co") {
		t.Errorf("approve: exit %d, stdout %q, stderr %q, want the issuer", code, stdout, stderr)
	}
}

func TestApprovalDocumentNamesUnconfirmedCertificates(t *testing.T) {
	change := approval.Change{New: true, UnconfirmedCertificates: true, Certificates: []config.CACertificate{{Issuer: "CN=device", SHA256: "aa11"}}}
	change.After.Origin = "https://wiki.example.test"
	got := approvalChangeJSON(&redact.Redactor{}, change, approval.Origin{}).Certificates
	if len(got) != 1 || got[0].Address != "https://wiki.example.test" || got[0].Issuer != "CN=device" || got[0].SHA256 != "aa11" {
		t.Errorf("certificates = %+v", got)
	}
}

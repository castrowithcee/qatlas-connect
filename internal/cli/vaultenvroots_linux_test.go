package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// The tracking tools of Matomo send no secret. Through a connection whose credential lies in the encrypted
// vault they still trust no certificate that only SSL_CERT_FILE names.
func TestTrackingThroughAVaultConnectionIgnoresEnvironmentCertificates(t *testing.T) {
	server := newTrustServer(t)
	dir := vaultCredentialFixture(t)
	seedEncryptedVault(t, dir, "wiki-vault", "token", canaryVault, "phrase-for-tests")
	config := fmt.Sprintf("version: 4\nservices:\n  stats:\n    provider: matomo\n    base_url: %s\n"+
		"credentials:\n  wiki-vault:\n    type: vault\nconnections:\n  stats:\n    service: stats\n"+
		"    credential: wiki-vault\n    targets: [site/1]\n"+
		"    tools: [matomo.tracking.record-page-view]\ndefaults: {}\n", server.URL)
	if err := os.WriteFile(configIn(dir), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	certs := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(certs, []byte(server.certPEM()), 0o600); err != nil {
		t.Fatal(err)
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// A process of its own: Go reads SSL_CERT_FILE once, at its first TLS connection.
	cmd := exec.Command(program, "invoke", "matomo.tracking.record-page-view", "--confirm", "--config", configIn(dir))
	cmd.Env = append(os.Environ(), runAsQatlasEnv+"=1", "SSL_CERT_FILE="+certs)
	cmd.Stdin = strings.NewReader(`{"idSite":1,"url":"https://example.org/"}`)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	if cmd.ProcessState.ExitCode() != exitRuntime || server.seen.Load() != 0 ||
		!strings.Contains(stderr.String(), "qconnect: tls: ") || !strings.Contains(stderr.String(), trustWayOut) {
		t.Errorf("exit %d, %d requests, stdout %q, stderr %q; want a refused certificate that names the way out",
			cmd.ProcessState.ExitCode(), server.seen.Load(), stdout.String(), stderr.String())
	}
}

// The vault process has no SSL_CERT_FILE of its own. A call and a connection test it runs for a caller that
// has one set refuse the certificate only named there and say so, and neither says it without the variable.
func TestTheVaultProcessNamesTheCallersEnvironmentCertificates(t *testing.T) {
	server := newTrustServer(t)
	dir := vaultCredentialFixture(t)
	content := fmt.Sprintf("version: 4\nservices:\n  wiki:\n    provider: bookstack\n    base_url: %s\n"+
		"credentials:\n  wiki-vault:\n    type: vault\nconnections:\n  wiki:\n    service: wiki\n"+
		"    credential: wiki-vault\n    targets: [book/1]\ndefaults: {}\n", server.URL)
	if err := os.WriteFile(configIn(dir), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	v := seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, "s3cret-phrase")
	if err := v.Set("wiki-vault", "token-secret", canaryVault, nil); err != nil {
		t.Fatal(err)
	}
	approveFixture(t, v, sharedRegistry(), configIn(dir))
	withVaultProcess(t, dir)
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	// The process starts before the variable is set, and would not inherit it anyway.
	if code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "unlock", "--config", configIn(dir)); code != exitOK {
		t.Fatalf("unlock: exit %d, stdout %s, stderr %s", code, stdout, stderr)
	}
	certs := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(certs, []byte(server.certPEM()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_DIR", "")
	cfg, err := config.Load(configIn(dir), sharedRegistry())
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := cfg.Resolve("wiki", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{certs, ""} {
		t.Setenv("SSL_CERT_FILE", value)
		wantCallerCertificatesNamed(t, configIn(dir), resolved, value != "")
	}
	if server.seen.Load() != 0 {
		t.Errorf("requests seen = %d, want none", server.seen.Load())
	}
}

// wantCallerCertificatesNamed runs a call and a connection test of the connection resolved and wants both to
// refuse the certificate, naming the way out only where named is set.
func wantCallerCertificatesNamed(t *testing.T, path string, resolved *config.Resolved, named bool) {
	t.Helper()
	code, stdout, stderr := runWithInput(t, &Options{}, "{}", "invoke", "bookstack.books.list", "--config", path)
	if code != exitRuntime || !strings.Contains(stderr, "qconnect: tls: ") || strings.Contains(stderr, trustWayOut) != named {
		t.Errorf("named %t: invoke exit %d, stdout %q, stderr %q", named, code, stdout, stderr)
	}
	// The window holds no passphrase, so only the vault process can test.
	check := connectionCheck(&Options{Config: path, Redactor: &redact.Redactor{}}, sharedRegistry())
	class, err := check(context.Background(), resolved)
	var failed *provider.TestFailure
	hinted := errors.As(err, &failed) && strings.Contains(failed.Text, trustWayOut)
	if class != provider.ClassTLS || (err != nil) != named || hinted != named {
		t.Errorf("named %t: test = %q, %v", named, class, err)
	}
}

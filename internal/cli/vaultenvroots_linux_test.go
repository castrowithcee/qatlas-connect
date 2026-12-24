package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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

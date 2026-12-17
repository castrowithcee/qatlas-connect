package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// These tests serve a provider over TLS with the certificate every httptest server presents, which the
// default transport of this binary trusts (see trustTestServers): a request with a secret of the encrypted
// vault must not, unless the service carries the certificate and its connection is approved with it.

const (
	trustPhrase  = "phrase-for-tests"
	trustMarkerA = "marker-trust-one"
	trustMarkerB = "marker-trust-two"
	trustWayOut  = "add the certificate to the service (ca_certificates) and approve its connections, or " +
		"install it in the operating system"
)

// trustServer answers the page list of a wiki and counts the requests that reach it.
type trustServer struct {
	*httptest.Server
	seen atomic.Int32
}

func newTrustServer(t *testing.T) *trustServer {
	t.Helper()
	s := &trustServer{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.seen.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"total": 0, "data": []any{}})
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *trustServer) certPEM() string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}))
}

// trustService is one service of trustConfig, with a connection of the same name.
type trustService struct {
	name, url, certs string
}

// trustConfig writes the services into the configuration in dir, each read through its own connection
// with the vault credential wiki-vault.
func trustConfig(t *testing.T, dir string, services ...trustService) {
	t.Helper()
	var b strings.Builder
	b.WriteString("version: 4\nservices:\n")
	for _, s := range services {
		fmt.Fprintf(&b, "  %s:\n    provider: bookstack\n    base_url: %s\n", s.name, s.url)
		if s.certs != "" {
			b.WriteString("    ca_certificates: |\n      " + strings.ReplaceAll(strings.TrimSpace(s.certs), "\n", "\n      ") + "\n")
		}
	}
	b.WriteString("credentials:\n  wiki-vault:\n    type: vault\nconnections:\n")
	for _, s := range services {
		fmt.Fprintf(&b, "  %s:\n    service: %s\n    credential: wiki-vault\n", s.name, s.name)
	}
	b.WriteString("defaults: {}\n")
	if err := os.WriteFile(configIn(dir), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// trustVault seeds dir with an encrypted vault holding the wiki credential, approves every connection of
// the configuration there as it is now, and returns a resolver that unlocks its own copy when asked.
func trustVault(t *testing.T, dir string) func() *secret.Resolver {
	t.Helper()
	v := seedEncryptedVault(t, dir, "wiki-vault", "token-id", trustMarkerA, trustPhrase)
	if err := v.Set("wiki-vault", "token-secret", trustMarkerB, nil); err != nil {
		t.Fatal(err)
	}
	approveConnections(t, dir, v)
	return func() *secret.Resolver {
		return secret.NewWith(func(string) string { return "" }, nil, nil, &redact.Redactor{}).
			WithVault(vault.New(dir), offeringPassphrase(trustPhrase))
	}
}

func invokeTrusted(t *testing.T, dir string, secrets *secret.Resolver, connection string) (int, string, string) {
	t.Helper()
	return runWithInput(t, &Options{Secrets: secrets}, "", "invoke", "bookstack.pages.list",
		"--connection", connection, "--config", configIn(dir))
}

// mcpTrusted calls the page list once per connection, in that order, through one MCP server, and returns
// the results by connection.
func mcpTrusted(t *testing.T, dir string, secrets *secret.Resolver, connections ...string) map[string]mcpToolResult {
	t.Helper()
	opts := testOptions(t, nil)
	opts.Config, opts.Secrets = configIn(dir), secrets
	var input strings.Builder
	for i, connection := range connections {
		fmt.Fprintf(&input, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{%s,"name":"invoke",`+
			`"arguments":{"operation":"bookstack.pages.list","connection":%q}}}`+"\n", i+1, mcpTestMeta, connection)
	}
	var out, errOut bytes.Buffer
	if err := newMCPServer(opts, sharedRegistry(), &out, &errOut).serve(context.Background(),
		strings.NewReader(input.String())); err != nil {
		t.Fatal(err)
	}
	responses := decodeMCPResponses(t, out.String())
	results := map[string]mcpToolResult{}
	for i, connection := range connections {
		results[fmt.Sprintf("%s#%d", connection, i+1)] = toolResultFrom(t, responses[fmt.Sprint(i+1)])
	}
	return results
}

// mcpCode returns the error code of a failed tool result.
func mcpCode(t *testing.T, result mcpToolResult) output.Code {
	t.Helper()
	var detail struct {
		Code output.Code `json:"code"`
	}
	decodeRaw(t, result.Structured, &detail)
	return detail.Code
}

// A certificate that only SSL_CERT_FILE or SSL_CERT_DIR names is not trusted for a secret of the encrypted
// vault, over the CLI and over MCP: the request fails before the server sees it, and the message names the
// way out.
func TestEncryptedVaultIgnoresEnvironmentCertificates(t *testing.T) {
	server := newTrustServer(t)
	dir := vaultCredentialFixture(t)
	trustConfig(t, dir, trustService{name: "wiki", url: server.URL})
	secrets := trustVault(t, dir)
	certDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(certDir, "ca.pem"), []byte(server.certPEM()), 0o600); err != nil {
		t.Fatal(err)
	}
	wayOut := runtime.GOOS == "linux"

	for _, variable := range []string{"SSL_CERT_FILE", "SSL_CERT_DIR"} {
		t.Run(variable, func(t *testing.T) {
			path := certDir
			if variable == "SSL_CERT_FILE" {
				path = filepath.Join(certDir, "ca.pem")
			}
			t.Setenv(variable, path)
			code, stdout, stderr := invokeTrusted(t, dir, secrets(), "wiki")
			if code != exitRuntime || stdout != "" || !strings.HasPrefix(stderr, "qconnect: tls: ") ||
				strings.Contains(stderr, trustWayOut) != wayOut || strings.Contains(stderr, trustMarkerA) {
				t.Errorf("CLI: exit %d, stdout %q, stderr %q; want a TLS failure that names the way out", code, stdout, stderr)
			}
			result := mcpTrusted(t, dir, secrets(), "wiki")["wiki#1"]
			if !result.IsError || mcpCode(t, result) != output.CodeTLS ||
				strings.Contains(result.Content[0].Text, trustWayOut) != wayOut {
				t.Errorf("MCP: %+v, want a TLS failure that names the way out", result)
			}
		})
	}
	if server.seen.Load() != 0 {
		t.Errorf("the server saw %d requests, want none", server.seen.Load())
	}
}

// The certificate entered for the service needs the connection approved with it: before, nothing leaves
// the vault; after, the request trusts it.
func TestServiceCertificateNeedsApproval(t *testing.T) {
	server := newTrustServer(t)
	dir := vaultCredentialFixture(t)
	trustConfig(t, dir, trustService{name: "wiki", url: server.URL})
	secrets := trustVault(t, dir)
	trustConfig(t, dir, trustService{name: "wiki", url: server.URL, certs: server.certPEM()})

	code, stdout, stderr := invokeTrusted(t, dir, secrets(), "wiki")
	if code != exitUsage || stdout != "" ||
		!strings.HasPrefix(stderr, "qconnect: approval-required: connection wiki is not approved") ||
		strings.Contains(stderr, trustMarkerA) || server.seen.Load() != 0 {
		t.Fatalf("unapproved certificate: exit %d, stdout %q, stderr %q, %d requests; want approval-required",
			code, stdout, stderr, server.seen.Load())
	}

	v := vault.New(dir)
	if _, err := v.Unlock(trustPhrase); err != nil {
		t.Fatal(err)
	}
	approveConnections(t, dir, v)
	code, stdout, stderr = invokeTrusted(t, dir, secrets(), "wiki")
	if code != exitOK || stderr != "" || server.seen.Load() != 1 {
		t.Fatalf("approved certificate: exit %d, stdout %q, stderr %q; want the request to arrive", code, stdout, stderr)
	}
}

// One MCP server serving two services keeps the certificate of one away from the other, whatever order
// their requests come in.
func TestServiceCertificatesStayWithTheirServiceInOneMCPServer(t *testing.T) {
	alpha, beta := newTrustServer(t), newTrustServer(t)
	dir := vaultCredentialFixture(t)
	trustConfig(t, dir, trustService{name: "alpha", url: alpha.URL, certs: alpha.certPEM()},
		trustService{name: "beta", url: beta.URL})
	secrets := trustVault(t, dir)

	results := mcpTrusted(t, dir, secrets(), "alpha", "beta", "alpha")
	for _, key := range []string{"alpha#1", "alpha#3"} {
		if results[key].IsError {
			t.Errorf("%s = %+v, want the service certificate trusted", key, results[key])
		}
	}
	if beta := results["beta#2"]; !beta.IsError || mcpCode(t, beta) != output.CodeTLS {
		t.Errorf("beta = %+v, want a TLS failure", beta)
	}
	if alpha.seen.Load() != 2 || beta.seen.Load() != 0 {
		t.Errorf("requests seen: alpha %d, beta %d; want 2 and none", alpha.seen.Load(), beta.seen.Load())
	}
}

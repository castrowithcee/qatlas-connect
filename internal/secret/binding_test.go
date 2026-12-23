package secret

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

// testCertPEM is the certificate of Go's TLS test server as PEM.
var testCertPEM = sync.OnceValue(func() string {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
})

// A request is sealed once a secret of an encrypted vault was handed out for it, its own or a forwarded
// one, and only then: a secret of the environment or of an unencrypted vault leaves it open. The value itself
// says the same, so a client built from it stays sealed without the request.
func TestSealedFollowsTheEncryptedVault(t *testing.T) {
	env := func(name string) string { return map[string]string{"WIKI_MARKER_VAR": "marker-env-value"}[name] }
	envConn := wikiConnection()
	envConn.Secrets = envCred("WIKI_MARKER_VAR")
	plain := vault.New(t.TempDir())
	vaulttest.Unencrypted(t, filepath.Dir(plain.Dir()))
	if err := plain.Set(credName, role, canaryVault, nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		r      *Resolver
		conn   *config.Resolved
		sealed bool
	}{
		{"environment", NewWith(env, nil, nil, nil), envConn, false},
		{"unencrypted vault", NewWith(nil, nil, nil, nil).WithVault(plain, nil), wikiConnection(), false},
		{"encrypted vault", attended(encryptedWiki(t)), wikiConnection(), true},
		{"read from an encrypted vault", NewWith(env, nil, nil, nil).FromEncryptedVault(), envConn, true},
	} {
		ctx := ForConnection(context.Background(), tc.conn)
		value, err := tc.r.Resolve(ctx, credName, tc.conn.Secrets, role)
		if err != nil || Sealed(ctx) != tc.sealed || value.Sealed != tc.sealed {
			t.Errorf("%s: err %v, request sealed %v, value sealed %v; want %v", tc.name, err, Sealed(ctx),
				value.Sealed, tc.sealed)
		}
	}
	if Sealed(context.Background()) {
		t.Error("an unbound request is sealed")
	}
}

func TestForwardedSecretOfAnEncryptedVaultSealsTheRequest(t *testing.T) {
	r, v, _ := encryptedForwardVault(t)
	resolved := releasingConnection("wiki", "user", "pass")
	if err := v.Approve([]vault.Scope{ScopeOf(resolved)}); err != nil {
		t.Fatal(err)
	}
	ctx := ForConnection(context.Background(), resolved)
	if Sealed(ctx) {
		t.Fatal("sealed before anything was handed out")
	}
	if _, err := r.ResolveForwarded(ctx, sharedRef(resolved)); err != nil || !Sealed(ctx) {
		t.Fatalf("ResolveForwarded() = %v, sealed %v, want sealed", err, Sealed(ctx))
	}
}

// The certificates of a service are bound into the scope by digest and carried by every request bound to a
// connection of it; certificates that do not parse are trusted by none and approved as nothing else.
func TestBindingCarriesTheServiceCertificates(t *testing.T) {
	if scope := ScopeOf(wikiConnection()); scope.CACertificates != nil {
		t.Errorf("scope without certificates = %q", scope.CACertificates)
	}
	conn := wikiConnection()
	conn.CACertificates = testCertPEM()
	digests := config.CACertificateDigests(conn.CACertificates)
	if got := ScopeOf(conn).CACertificates; len(digests) != 1 || strings.Join(got, ",") != digests[0] {
		t.Errorf("scope certificates = %q, want %q", got, digests)
	}
	origin, roots := ServiceRoots(ForConnection(context.Background(), conn))
	if origin != conn.BaseURL || len(roots) != 1 {
		t.Errorf("ServiceRoots() = %q, %d certificates, want the endpoint and one", origin, len(roots))
	}

	conn.CACertificates = "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"
	if _, roots := ServiceRoots(ForConnection(context.Background(), conn)); roots != nil {
		t.Error("certificates that do not parse are trusted")
	}
	if got := ScopeOf(conn).CACertificates; len(got) != 1 || !strings.HasPrefix(got[0], "unreadable:") {
		t.Errorf("scope of unreadable certificates = %q", got)
	}
}

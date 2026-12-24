package secret

import (
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

func TestForConnectionMarksOnlyWhatReachesAnEncryptedVault(t *testing.T) {
	encrypted := vault.New(t.TempDir())
	if err := encrypted.Encrypt("phrase-for-tests"); err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		kind string
		env  map[string]string
		want bool
	}{
		"vault":                    {config.CredentialTypeVault, nil, true},
		"one role from a variable": {config.CredentialTypeVault, map[string]string{"QCONNECT_WIKI_ID": "x"}, true},
		"all roles from variables": {config.CredentialTypeVault, map[string]string{"QCONNECT_WIKI_ID": "x", "QCONNECT_WIKI_KEY": "y"}, false},
		"keyring":                  {config.CredentialTypeKeyring, nil, false},
	} {
		r := NewWith(func(key string) string { return tt.env[key] }, nil, nil, &redact.Redactor{}).WithVault(encrypted, nil)
		resolved := &config.Resolved{Name: "wiki", Credential: "wiki", SecretRoles: []string{"id", "key"},
			Secrets: config.Credential{Type: tt.kind}}
		if got := VaultConnection(r.ForConnection(t.Context(), resolved)); got != tt.want {
			t.Errorf("%s: marked %t, want %t", name, got, tt.want)
		}
	}
}

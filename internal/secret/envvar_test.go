package secret

import (
	"context"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

func TestDerivedEnvNameUsesNewPrefix(t *testing.T) {
	if got := DerivedEnvName("wiki-reader", "token-id"); got != "QCONNECT_WIKI_READER_TOKEN_ID" {
		t.Fatalf("got %q", got)
	}
}

func TestEnvTypeCredentialKeepsItsOwnName(t *testing.T) {
	env := map[string]string{"QATLAS_FOO": "v"}
	r := NewWith(func(k string) string { return env[k] }, nil, nil, nil)
	cred := config.Credential{Type: config.CredentialTypeEnv, Values: map[string]string{role: "QCONNECT_FOO"}}
	if _, err := r.Resolve(context.Background(), credName, cred, role); err == nil {
		t.Fatal("an env credential must read exactly the variable it names")
	}
}

func TestSystemStoreSelectorName(t *testing.T) {
	t.Setenv(StoreSelector, "")
	t.Setenv("QATLAS_CREDENTIAL_STORE", "none")
	store, err := SystemStore()
	if err != nil {
		t.Fatal(err)
	}
	if _, none := store.(unavailableStore); none {
		t.Fatal("the former variable still switches the store off")
	}
}

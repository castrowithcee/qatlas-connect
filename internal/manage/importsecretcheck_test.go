package manage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

// storedLists renders the four secret lists of a plan.
func storedLists(p *ImportPlan) string {
	return fmt.Sprint("without", p.CredentialsWithoutSecret, " keep", p.CredentialsKeepSecret,
		" take", p.CredentialsTakeStoredSecret, " unchecked", p.CredentialsSecretUnchecked)
}

// planSpare imports the vault credential spare-key and the keyring credential mail-key into dst.
func planSpare(t *testing.T, dst *importWorld, mode ImportMode) *ImportPlan {
	t.Helper()
	file, _ := exported(t, ExportSelection{Credentials: []string{"mail-key", "spare-key"}})
	return mustPlan(t, dst.transferWorld, file, mode)
}

func TestImportPlanNamesStoredSecrets(t *testing.T) {
	dst := newImportWorld(t, "")
	if got := storedLists(planSpare(t, dst, ImportModeCreate)); got != "without[mail-key spare-key] keep[] take[] unchecked[]" {
		t.Errorf("empty stores: %s", got)
	}

	dst.sec.entries["mail-key.api-key"] = secOldKeyring
	vaulttest.Unencrypted(t, filepath.Dir(dst.v.Dir()))
	if err := dst.v.Set("spare-key", "api-key", secOldVault, asking("")); err != nil {
		t.Fatal(err)
	}
	plan := planSpare(t, dst, ImportModeCreate)
	if got := storedLists(plan); got != "without[] keep[] take[mail-key spare-key] unchecked[]" {
		t.Errorf("left-over secrets: %s", got)
	}
	noValues(t, "the plan", fmt.Sprintf("%+v %v", *plan, plan.secrets))
}

func TestImportPlanCannotCheckTheStores(t *testing.T) {
	dst := newImportWorld(t, "")
	dst.sec.readErr["api-key"] = errors.New("keyring locked")
	if err := dst.v.Set("other", "api-key", secOldVault, asking(secVaultPP)); err != nil {
		t.Fatal(err)
	}
	dst.v.Forget()
	if got := storedLists(planSpare(t, dst, ImportModeCreate)); got != "without[] keep[] take[] unchecked[mail-key spare-key]" {
		t.Errorf("locked stores: %s", got)
	}
}

func TestImportPlanOfAChangedStore(t *testing.T) {
	// mail-key is a keyring credential in the file and spare-key a vault one; the target has them swapped.
	const swapped = `version: 1
credentials:
  mail-key: {type: vault}
  spare-key: {type: keyring}
`
	dst := newImportWorld(t, swapped)
	dst.sec.entries["spare-key.api-key"] = secOldKeyring
	if got := storedLists(planSpare(t, dst, ImportModeOverwrite)); got != "without[mail-key spare-key] keep[] take[] unchecked[]" {
		t.Errorf("changed store: %s", got)
	}
	vaulttest.Unencrypted(t, filepath.Dir(dst.v.Dir()))
	if err := dst.v.Set("spare-key", "api-key", secOldVault, asking("")); err != nil {
		t.Fatal(err)
	}
	if got := storedLists(planSpare(t, dst, ImportModeOverwrite)); got != "without[mail-key] keep[] take[spare-key] unchecked[]" {
		t.Errorf("changed store with a secret there: %s", got)
	}
}

// A credentials.yaml entry counts as nothing stored, and an unreachable keyring is waited for once, not once
// per role.
func TestImportPlanAsksTheResolver(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, secret.FileName)
	body := "allow_plaintext: true\ncredentials:\n  mail-key:\n    api-key: " + secOldKeyring + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &countingStore{err: secret.ErrTimedOut}
	s := &Service{secrets: secret.NewWith(nil, store, secret.NewFile(path), nil)}
	cred := config.Credential{Type: config.CredentialTypeKeyring, Forward: true, Fields: []string{"a", "b", "c"}}
	if got := s.storedSecret(nil, "payload", cred); got != storedUnknown || store.reads != 1 {
		t.Errorf("unreachable keyring: answer %d after %d reads", got, store.reads)
	}
	store.err = secret.ErrNoEntry
	s = &Service{secrets: secret.NewWith(nil, store, secret.NewFile(path), nil)}
	if got := s.storedInKeyring("mail-key", "api-key"); got != storedNone {
		t.Errorf("plaintext file: answer %d", got)
	}
}

type countingStore struct {
	err   error
	reads int
}

func (s *countingStore) Get(context.Context, string) (string, error) { s.reads++; return "", s.err }
func (s *countingStore) Set(string, string) error                    { return s.err }
func (s *countingStore) Delete(string) error                         { return s.err }

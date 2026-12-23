package cli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// unlockedCLIVault is the vault below dir, unlocked with passphrase.
func unlockedCLIVault(t *testing.T, dir, passphrase string) *vault.Vault {
	t.Helper()
	v := vault.New(dir)
	if _, err := v.Unlock(passphrase); err != nil {
		t.Fatalf("Unlock() = %v", err)
	}
	return v
}

// 'vault decrypt' is gone: an encrypted vault cannot be switched back.
func TestVaultHasNoDecryptCommand(t *testing.T) {
	dir := vaultCredentialFixture(t)
	seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, "s3cret-phrase")
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))

	code, stdout, _ := runWithInput(t, &Options{}, "", "vault", "decrypt", "--confirm", "--config", configIn(dir))
	if code == exitOK {
		t.Fatalf("exit code = %d, want a failure (stdout: %s)", code, stdout)
	}
	if state, err := vault.New(dir).State(); err != nil || state != vault.StateLocked {
		t.Fatalf("State() = %v, %v, want locked, nil", state, err)
	}
}

func TestVaultEncryptCreatesAnEmptyVault(t *testing.T) {
	dir := vaultCredentialFixture(t)
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))

	code, _, stderr := runWithInput(t, &Options{}, "", "vault", "encrypt", "--config", configIn(dir))
	if code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, exitOK, stderr)
	}
	v := vault.New(dir)
	if state, err := v.State(); err != nil || state != vault.StateLocked {
		t.Fatalf("State() = %v, %v, want locked, nil", state, err)
	}
	if _, err := v.Unlock("s3cret-phrase"); err != nil {
		t.Fatalf("Unlock() = %v", err)
	}
	if st, err := v.Status(); err != nil || st.Entries != 0 {
		t.Errorf("Status() = %+v, %v, want no entries", st, err)
	}
}

// The first secret of a vault needs a passphrase: an empty one, or no terminal to ask on, stores nothing.
func TestCredentialSetRefusesAnEmptyFirstPassphrase(t *testing.T) {
	for name, ask := range map[string]vault.PassphraseFunc{
		"empty":       offeringPassphrase(""),
		"no terminal": sequencedPassphrases(),
	} {
		t.Run(name, func(t *testing.T) {
			dir := vaultCredentialFixture(t)
			withVaultPassphrase(t, ask)

			code, _, stderr := runWithInput(t, &Options{}, canaryVault,
				"credential", "set", "wiki-vault", "token-id", "--config", configIn(dir))
			if code == exitOK || !strings.Contains(stderr, "passphrase") {
				t.Fatalf("exit code = %d, stderr %q, want a refusal naming the passphrase", code, stderr)
			}
			if state, err := vault.New(dir).State(); err != nil || state != vault.StateAbsent {
				t.Errorf("State() = %v, %v, want absent: nothing is written", state, err)
			}
		})
	}
}

package cli

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitcli "github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
)

// answerGate is askGate in tests: a request the gate would ask about at the terminal is answered by
// readVaultConfirm, with an unreadable answer as a no, and every other one is checked by the gate itself.
func answerGate(gate *cobracli.Gate, req cobracli.Request) error {
	if req.Changes {
		return gate.Run(req, func() error { return nil })
	}
	confirmed, err := readVaultConfirm(req.Question + " [y/N] ")
	switch {
	case errors.Is(err, vault.ErrNoTerminal):
		return &kitcli.Failure{Code: output.CodeConfirmationRequired, Usage: true, Message: "no terminal is available for confirmation"}
	case err != nil || !confirmed:
		return &kitcli.Failure{Code: output.CodeConfirmationDeclined, Usage: true, Message: "confirmation was declined"}
	}
	return nil
}

// A name from the command line cannot redraw the question it stands in.
func TestAQuestionShowsControlCharacters(t *testing.T) {
	var asked string
	withVaultConfirm(t, func(q string) (bool, error) { asked = q; return false, nil })
	if confirmed, err := confirmChange(&Options{}, nil, false, "revoke a\x1b[2K\r\u202eb?\nContinue?"); confirmed || err != nil {
		t.Errorf("confirmed %v, %v", confirmed, err)
	}
	if want := `revoke a\x1b[2K\r\u202eb?` + "\nContinue? [y/N] "; asked != want {
		t.Errorf("asked %q, want %q", asked, want)
	}
}

// An agent is never asked, also where it has a terminal: without both flags each of the commands is refused
// and changes nothing.
func TestAgentsConfirmChangesWithBothFlags(t *testing.T) {
	withVaultConfirm(t, func(q string) (bool, error) {
		t.Errorf("an agent was asked %q", q)
		return true, nil
	})
	dir := keyringFixture(t)
	store := secret.NewMemoryStore()
	_ = store.Set(secret.StoreKey("vault-reader", "token-id"), canaryStored)
	consentDir := consentFixture(t)
	consents := secret.NewMemoryStore()
	_ = consents.Set(secret.StoreKey("sample-keyring", config.RoleRefreshToken), consentTestRefresh)
	endpoints := &sampleEndpoints{revoke: http.StatusOK}
	tokenDir := encryptedTokenFixture(t)
	createAgentToken(t, tokenDir, "kunde-a", "wiki")
	file, target := exportAll(t, transferSource(t)), transferTarget(t)

	for _, flags := range [][]string{nil, {"--yes"}, {"--confirm"}} {
		flags = append([]string{"--agent"}, flags...)
		check := func(name string, code int, stderr string) {
			t.Helper()
			if code != exitUsage || !strings.Contains(stderr, "confirmation-required") {
				t.Errorf("%s %v: exit %d, stderr %q, want confirmation-required", name, flags, code, stderr)
			}
		}
		code, _, stderr := runWithInput(t, testOptionsIn(t, dir, store), "",
			append([]string{"credential", "delete", "vault-reader", "token-id", "--config", configIn(dir)}, flags...)...)
		check("credential delete", code, stderr)

		buffer := &syncBuffer{}
		code, _ = runConsent(t, testOptionsIn(t, consentDir, consents), consentRegistry(t, endpoints), buffer,
			append([]string{"credential", "revoke", "sample-keyring", "--config", configIn(consentDir)}, flags...)...)
		check("credential revoke", code, buffer.String())

		withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
		code, _, stderr = runWithInput(t, &Options{}, "",
			append([]string{"vault", "token", "revoke", "kunde-a", "--config", configIn(tokenDir)}, flags...)...)
		check("vault token revoke", code, stderr)

		code, _, stderr = runTransfer(t, target, append([]string{"config", "import", file}, flags...)...)
		check("config import", code, stderr)
	}

	if _, err := store.Get(context.Background(), secret.StoreKey("vault-reader", "token-id")); err != nil {
		t.Errorf("the secret is gone: %v", err)
	}
	if _, err := consents.Get(context.Background(), secret.StoreKey("sample-keyring", config.RoleRefreshToken)); err != nil || len(endpoints.seen()) != 0 {
		t.Errorf("the consent was revoked: %v, %v", err, endpoints.seen())
	}
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	if _, stdout, _ := runWithInput(t, &Options{}, "", "vault", "token", "list", "--config", configIn(tokenDir)); !strings.Contains(stdout, "kunde-a") {
		t.Errorf("the token is gone: %q", stdout)
	}
	if _, err := os.Stat(configIn(target)); err == nil {
		t.Error("the import wrote a configuration")
	}
}

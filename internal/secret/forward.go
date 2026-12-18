package secret

import (
	"fmt"
	"runtime"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// forwardRemedy is the remedy for a forward credential, which is read from the vault or the keyring alone, so
// it names no environment variable. It is empty where the vault could not be read: Err says why, and storing
// the secret again would fail the same way or replace one that is there.
func (e *MissingSecretError) forwardRemedy() string {
	if e.Type == config.CredentialTypeVault {
		if e.Err != nil {
			return ""
		}
		return fmt.Sprintf("store it in the vault with 'qconnect credential set %s %s'", e.Credential, e.Role)
	}
	if advice := StoreAdvice(StoreStage(e.Checked), runtime.GOOS); advice != "" {
		return advice
	}
	return fmt.Sprintf("store it in the system keyring with 'qconnect credential set %s %s'", e.Credential, e.Role)
}

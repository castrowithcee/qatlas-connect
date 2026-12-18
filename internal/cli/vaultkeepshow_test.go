//go:build linux || darwin || windows

package cli

import (
	"strings"
	"testing"
)

// A vault kept unlocked shows that it stays unlocked in place of the time it locks itself, in the status and
// after a call opened it, and the settings name the setting.
func TestStatusAndSettingsShowAVaultKeptUnlocked(t *testing.T) {
	dir, _, _ := keptVaultFixture(t)
	if code, stdout, stderr := invokeAsProcess(t, dir); code != 0 {
		t.Fatalf("invoke: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "status", "--config", configIn(dir))
	shown := strings.ToLower(stdout)
	if code != exitOK || !strings.Contains(shown, "keep_unlocked") ||
		!strings.Contains(shown, "idle timeout and max unlock do not apply") || strings.Contains(shown, "locks_at") {
		t.Fatalf("vault status: exit %d, stdout %q, stderr %q, want keep_unlocked and no locks_at", code, stdout, stderr)
	}
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	code, stdout, stderr = runWithInput(t, &Options{}, "", "vault", "settings", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stdout, "keep unlocked: on") {
		t.Fatalf("vault settings: exit %d, stdout %q, stderr %q, want keep unlocked: on", code, stdout, stderr)
	}
}

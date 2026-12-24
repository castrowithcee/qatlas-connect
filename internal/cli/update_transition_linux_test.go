package cli

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

// stepProgram is a stand-in program whose transition step ends with code and which otherwise reads every
// configuration but one with the version line 99, like rollbackProgram.
func stepProgram(code int) string {
	return fmt.Sprintf("#!/bin/sh\n[ \"$1\" = transition ] && exit %d\n%s", code, strings.TrimPrefix(rollbackProgram, "#!/bin/sh\n"))
}

const (
	stepFailed   = 3
	stepReverted = 79
)

// A step that fails without taking anything back leaves the older program installed: the restored
// configuration stays, the message says so and how to run the step again.
func TestRollbackKeepsTheRestoreWhenTheTransitionStepFails(t *testing.T) {
	withInteractive(t, false)
	withChosenProgram(t, stepProgram(stepFailed))
	f := newRollbackFixture(t, unreadableConfig, rollbackBackups())
	code, stderr, program := f.run(t, nil, "--yes", "--confirm", "--restore-backup")
	if code == exitOK || program != stepProgram(stepFailed) {
		t.Fatalf("exit code = %d, stderr = %q, program %q", code, stderr, program)
	}
	if got, _ := os.ReadFile(f.config); string(got) != rollbackBackups()[newestReadable] {
		t.Errorf("configuration = %q, want the restored backup", got)
	}
	for _, want := range []string{"v3.11.0 is installed", "transition step did not complete", "qconnect transition v4.0.0", newestReadable} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q: %q", want, stderr)
		}
	}
}

// A step that takes everything back is a failed rollback: the program and the configuration are as before.
func TestRollbackPutsEverythingBackWhenTheTransitionStepIsReverted(t *testing.T) {
	withInteractive(t, false)
	withChosenProgram(t, stepProgram(stepReverted))
	f := newRollbackFixture(t, unreadableConfig, rollbackBackups())
	code, stderr, program := f.run(t, nil, "--yes", "--confirm", "--restore-backup")
	if code == exitOK || program != "old-program" {
		t.Fatalf("exit code = %d, stderr = %q, program %q", code, stderr, program)
	}
	if got, _ := os.ReadFile(f.config); string(got) != unreadableConfig {
		t.Errorf("configuration = %q, want the previous one back", got)
	}
	if strings.Contains(stderr, "is installed") {
		t.Errorf("stderr says the version is installed: %q", stderr)
	}
}

// An update whose step does not end with 0 never commits the handover: the vault process locks itself. The
// new program stays unless the step reverted it.
func TestUpdateWithAFailedTransitionStepLocksTheVault(t *testing.T) {
	for _, tt := range []struct {
		name      string
		code      int
		installed bool
	}{{"failed", stepFailed, true}, {"reverted", stepReverted, false}} {
		for surface := range updateSurfaces {
			t.Run(tt.name+"/"+surface, func(t *testing.T) {
				withChosenProgram(t, stepProgram(tt.code))
				dir := encryptedVaultFixture(t, "")
				signer := releasetest.NewSigner(t)
				client := handoverServer(t, dir, signer.PublicKey())
				run := runHandoverUpdate(t, surface, dir, signer, signer.PublicKey(), client)
				if run.err == nil {
					t.Fatalf("no error: %+v", run)
				}
				if got := run.program == stepProgram(tt.code); got != tt.installed {
					t.Errorf("new program installed = %v, want %v", got, tt.installed)
				}
				if got := strings.Contains(run.err.Error(), "is installed"); got != tt.installed {
					t.Errorf("error says installed = %v, want %v: %v", got, tt.installed, run.err)
				}
				// The vault process locks itself once it sees the closed connection, after the update returned.
				for end := time.Now().Add(10 * time.Second); running(client) && time.Now().Before(end); {
					time.Sleep(5 * time.Millisecond)
				}
				if running(client) {
					t.Error("the vault process still runs although the step did not end with 0")
				}
				// The command carries its note in the error text, the editor's updater in Note.
				said := run.note + run.err.Error()
				if strings.Contains(said, "handed over to the new program") {
					t.Errorf("the handover was committed: %q", said)
				}
				if !strings.Contains(said, "locked itself") {
					t.Errorf("the vault process is not said to have locked itself: %q", said)
				}
			})
		}
	}
}

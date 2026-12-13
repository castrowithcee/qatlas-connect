package selfupdate

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	kitselfupdate "github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-connect/internal/selfupdate/selfupdatetest"
)

// installWithStep installs a release whose transition step ends with code and reports what the installation
// returned, whether the hook after the replacement ran, and the installed program.
func installWithStep(t *testing.T, code int) (result Result, err error, afterRan bool, executable string) {
	t.Helper()
	t.Setenv(transitionExitEnv, strconv.Itoa(code))
	signer := releasetest.NewSigner(t)
	server := selfupdatetest.NewServer(t, programRelease(t, signer, "v3.1.0"))
	_, executable = installedPrefix(t)
	client := clientFor(server, signer, "v3.0.0", executable)
	client.AfterReplace = func(context.Context, Release) { afterRan = true }
	result, err = client.Update(context.Background())
	return result, err, afterRan, executable
}

// A step that ends with another code leaves the new program installed: the result says so, the error names
// the version and how to run the step again, and nothing is handed over.
func TestTransitionStepFailureKeepsTheInstallation(t *testing.T) {
	result, err, afterRan, executable := installWithStep(t, 3)
	var incomplete *TransitionIncompleteError
	if !errors.As(err, &incomplete) {
		t.Fatalf("Update() error = %v, want a TransitionIncompleteError", err)
	}
	if !result.Updated || result.Latest != "v3.1.0" || result.Current != "v3.0.0" {
		t.Errorf("result = %+v, want the installed release", result)
	}
	for _, want := range []string{"v3.1.0 is installed", "did not complete", "qconnect transition v3.0.0"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message %q does not say %q", err, want)
		}
	}
	if afterRan {
		t.Error("AfterReplace ran although the step did not end with 0")
	}
	assertRegular(t, executable, newBinary)
}

// A step that reports it took everything back is a failure: the previous program is installed again.
func TestTransitionStepRevertedRestoresThePreviousProgram(t *testing.T) {
	result, err, afterRan, executable := installWithStep(t, kitselfupdate.ExitTransitionReverted)
	var step *kitselfupdate.TransitionError
	var incomplete *TransitionIncompleteError
	if err == nil || !errors.As(err, &step) || !step.Reverted || errors.As(err, &incomplete) {
		t.Fatalf("Update() error = %v, want a reverted transition error", err)
	}
	if result.Updated || afterRan {
		t.Errorf("result = %+v, after hook ran: %v", result, afterRan)
	}
	assertRegular(t, executable, "old-binary")
}

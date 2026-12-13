package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/selfupdate"
)

// The transition step ends with 0 and prints nothing, takes the previous version as its argument and
// ignores it, creates nothing in the configuration directory, and stays out of help.
func TestTransitionStepSucceedsSilentlyAndTouchesNothing(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{selfupdate.TransitionCommand}, {selfupdate.TransitionCommand, "v3.8.0"}} {
		code, stdout, stderr := runWithInput(t, &Options{}, "", append([]string{"--config", configIn(dir)}, args...)...)
		if code != exitOK || stdout != "" || stderr != "" {
			t.Errorf("%v: exit code %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("the step created %d files in the configuration directory", len(entries))
	}
}

func TestTransitionStepIsHidden(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"help"}} {
		_, stdout, stderr := runWithInput(t, &Options{}, "", args...)
		if strings.Contains(stdout+stderr, selfupdate.TransitionCommand) {
			t.Errorf("%v shows the transition step", args)
		}
	}
	if cmd, _, err := newRootCommand(&Options{}, sharedRegistry()).Find([]string{selfupdate.TransitionCommand}); err != nil || !cmd.Hidden {
		t.Errorf("the transition step is not a hidden command: %v", err)
	}
}

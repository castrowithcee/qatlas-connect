package cli

import (
	"context"
	"strings"
	"testing"
)

var boundaryReleases = []chosenRelease{{tag: "v4.2.0"}, {tag: "v3.9.0"}, {tag: "v3.8.0"}, {tag: "v3.7.1"}}

// A rollback to the newest version without the transition step or an older one is refused before anything
// is downloaded or changed, and the notice names the installer; the version just above it is still a rollback.
func TestUpdateToRefusesARollbackBelowTheTransitionStep(t *testing.T) {
	for _, tag := range []string{"v3.8.0", "v3.7.1"} {
		var replaced int
		executable := installedProgram(t)
		updater := chosenUpdater(t, executable, boundaryReleases, &replaced)
		withInteractive(t, false)
		code, _, stderr := runWithInput(t, &Options{Updater: updater}, "",
			"update", "--config", configIn(t.TempDir()), "--to", tag, "--yes", "--confirm")
		if code != exitUsage || replaced != 0 || !strings.Contains(stderr, "QCONNECT_VERSION="+tag) || !strings.Contains(stderr, "nothing was changed") {
			t.Errorf("%s: exit code %d, replaced %d, stderr %q", tag, code, replaced, stderr)
		}
	}
	// The same refusal in the editor, which asks before it downloads.
	updater := chosenUpdater(t, installedProgram(t), boundaryReleases, new(int))
	u := versionUpdaterFor(t, t.TempDir(), updater)
	if _, err := u.PrepareRollback(context.Background(), "v3.8.0", nil); err == nil || !strings.Contains(err.Error(), "QCONNECT_VERSION=v3.8.0") {
		t.Errorf("PrepareRollback(v3.8.0) = %v", err)
	}
	if _, err := u.PrepareRollback(context.Background(), "v3.9.0", nil); err != nil {
		t.Errorf("PrepareRollback(v3.9.0) = %v", err)
	}
}

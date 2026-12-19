package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/selfupdate"
)

var boundaryReleases = []chosenRelease{{tag: "v4.2.0"}, {tag: "v3.11.0"}, {tag: "v3.10.0"}, {tag: "v3.8.0"}}

// A rollback to the newest version that cannot read a vault moved to post-quantum keys or an older one is
// refused before anything is downloaded or changed, and the notice names the reason; the version just above
// it is still a rollback.
func TestUpdateToRefusesARollbackBelowTheHybridVault(t *testing.T) {
	for _, tag := range []string{"v3.10.0", "v3.8.0"} {
		var replaced int
		executable := installedProgram(t)
		updater := chosenUpdater(t, executable, boundaryReleases, &replaced)
		withInteractive(t, false)
		code, _, stderr := runWithInput(t, &Options{Updater: updater}, "",
			"update", "--config", configIn(t.TempDir()), "--to", tag, "--yes", "--confirm")
		if code != exitUsage || replaced != 0 || !strings.Contains(stderr, "post-quantum") || !strings.Contains(stderr, "nothing was changed") {
			t.Errorf("%s: exit code %d, replaced %d, stderr %q", tag, code, replaced, stderr)
		}
	}
	// The same refusal in the editor, which asks before it downloads.
	updater := chosenUpdater(t, installedProgram(t), boundaryReleases, new(int))
	u := versionUpdaterFor(t, t.TempDir(), updater)
	if _, err := u.PrepareRollback(context.Background(), "v3.10.0", nil); err == nil || !strings.Contains(err.Error(), "post-quantum") {
		t.Errorf("PrepareRollback(v3.10.0) = %v", err)
	}
	if _, err := u.PrepareRollback(context.Background(), "v3.11.0", nil); err != nil {
		t.Errorf("PrepareRollback(v3.11.0) = %v", err)
	}
}

// The help names the same limit the check refuses.
func TestUpdateHelpNamesTheRollbackLimit(t *testing.T) {
	update, _, err := newRootCommand(&Options{}, sharedRegistry()).Find([]string{"update"})
	if err != nil {
		t.Fatal(err)
	}
	help := update.Long
	if want := "A rollback to " + selfupdate.LastWithoutHybridVault + " or older"; !strings.Contains(help, want) {
		t.Errorf("help lacks %q", want)
	}
}

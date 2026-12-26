package manage

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// outdatedExport exports the connections with the targets of wiki marked as outdated.
func outdatedExport(t *testing.T, targets []string) string {
	t.Helper()
	src := newTransferWorld(t, transferSource)
	cfg := src.load()
	conn := cfg.Connections["wiki"]
	conn.Target, conn.Targets, conn.TargetsOutdated = "", targets, true
	cfg.Connections["wiki"] = conn
	path := filepath.Join(t.TempDir(), "source.yaml")
	saveWithoutLock(t, path, cfg, setupCatalog{})
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "outdated.yaml")
	if _, err := newTransferWorld(t, string(text)).svc.ExportConfig(grantedProof(t), ExportSelection{All: true}, out); err != nil {
		t.Fatalf("ExportConfig() = %v", err)
	}
	return out
}

func TestImportKeepsTheMarkOfOutdatedTargets(t *testing.T) {
	path := outdatedExport(t, []string{"spaces/former"})
	outdated := func(faults []config.Problem) bool {
		return slices.ContainsFunc(faults, func(p config.Problem) bool { return p.Code == config.CodeTargetsOutdated })
	}
	for name, target := range map[string]string{"new connection": "", "replaced connection": transferSource} {
		t.Run(name, func(t *testing.T) {
			dst := newTransferWorld(t, target)
			plan := mustPlan(t, dst, path, ImportModeOverwrite)
			if e := entry(plan, ImportConnections, "wiki"); !outdated(e.Faults) {
				t.Errorf("faults of the plan = %v, want %s", e.Faults, config.CodeTargetsOutdated)
			}
			if _, err := dst.svc.ApplyImport(grantedProof(t), plan); err != nil {
				t.Fatalf("ApplyImport() = %v", err)
			}
			got := dst.load()
			if !got.Connections["wiki"].TargetsOutdated || !outdated(config.Problems(got.Validate())) {
				t.Errorf("wiki after the import: marked %v, problems %v", got.Connections["wiki"].TargetsOutdated, got.Validate())
			}
		})
	}
}

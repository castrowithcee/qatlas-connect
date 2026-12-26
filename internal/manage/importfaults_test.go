package manage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// foreignPath is absolute on no system the tests run on, as a path of the exporting system can be here.
const foreignPath = "elsewhere:/home/person/work"

// withForeignPath exports both connections and gives wiki a directory that is none on this system.
func withForeignPath(t *testing.T) string {
	t.Helper()
	path, _ := exported(t, ExportSelection{All: true})
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(data), "        service: wiki\n",
		"        service: wiki\n        files:\n            read:\n                - "+foreignPath+"\n", 1)
	if text == string(data) {
		t.Fatal("the export changed its form")
	}
	out := filepath.Join(t.TempDir(), "foreign.yaml")
	if err := os.WriteFile(out, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return out
}

// One faulty entry is taken over as it is and locks its own connection; everything else is imported sound.
func TestImportTakesOverAFaultyConnectionLocked(t *testing.T) {
	path := withForeignPath(t)
	for _, mode := range []ImportMode{ImportModeCreate, ImportModeMerge, ImportModeOverwrite} {
		t.Run(string(mode), func(t *testing.T) {
			dst := newTransferWorld(t, "")
			plan := mustPlan(t, dst, path, mode)
			for _, e := range plan.Entries {
				faulty := e.Section == ImportConnections && e.Name == "wiki"
				if (len(e.Faults) > 0) != faulty {
					t.Errorf("%s %s: faults = %v", e.Section, e.Name, e.Faults)
				}
			}
			res, err := dst.svc.ApplyImport(grantedProof(t), plan)
			if err != nil {
				t.Fatalf("ApplyImport() = %v", err)
			}
			if locked := res.Locked(); len(locked) != 1 || locked[0] != "wiki" {
				t.Errorf("locked = %v, want wiki", locked)
			}
			got := dst.load()
			if !got.Faulty("wiki") || got.Faulty("mail") || len(got.Connections) != 2 {
				t.Errorf("faulty: wiki %v, mail %v of %d", got.Faulty("wiki"), got.Faulty("mail"), len(got.Connections))
			}
			if read := got.Connections["wiki"].Files.Read; len(read) != 1 || read[0] != foreignPath {
				t.Errorf("files.read = %v, want the value of the file", read)
			}
		})
	}
}

// A faulty entry can be exported again, so a move does not end at the installation that received it.
func TestExportKeepsAFaultyEntry(t *testing.T) {
	dst := newTransferWorld(t, "")
	if _, err := dst.svc.ApplyImport(grantedProof(t), mustPlan(t, dst, withForeignPath(t), ImportModeCreate)); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "again.yaml")
	if _, err := dst.svc.ExportConfig(grantedProof(t), ExportSelection{All: true}, out); err != nil {
		t.Fatalf("ExportConfig() = %v", err)
	}
	mustPlan(t, newTransferWorld(t, ""), out, ImportModeCreate)
}

// An import never breaks a connection of the target that is not part of the file.
func TestImportBreaksNoConnectionOutsideTheFile(t *testing.T) {
	path, _ := exported(t, ExportSelection{Services: []string{"wiki"}})
	// own uses the target's service wiki with a credential of another provider than the file's service.
	text := strings.Replace(targetConfig, "provider: docs\n        base_url: https://target-wiki.example.test",
		"provider: mail\n        base_url: https://target-wiki.example.test", 1)
	dst := newTransferWorld(t, strings.Replace(text, "service: own", "service: wiki", 1))
	_, err := dst.svc.PlanImport(path, ImportModeOverwrite)
	var refused *ImportRefusedError
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), "connections.own") {
		t.Fatalf("PlanImport() = %v, want the break of own refused", err)
	}
}

// Nothing reaches a provider through a faulty service: a setup cannot build a connection on it.
func TestASetupRefusesAFaultyService(t *testing.T) {
	text := strings.Replace(targetConfig, "https://own.example.test", "ftp://own.example.test", 1)
	cfg := newTransferWorld(t, text).load()
	draft := ConnectionDraft{Provider: "mail", Service: "own", Credential: "own-key"}
	if _, err := draftResolved(cfg, draft); len(config.Problems(err)) == 0 {
		t.Errorf("draftResolved() = %v, want the fault of the service", err)
	}
}

package config

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// decodeStrict is Decode for a file that must hold no fault either: it returns the faults Decode admits.
func decodeStrict(r io.Reader, providers ...ProviderCatalog) (*Config, error) {
	cfg, err := Decode(r, providers...)
	if err == nil {
		err = cfg.Validate()
	}
	return cfg, err
}

// loadStrict is Load as decodeStrict is Decode.
func loadStrict(path string, providers ...ProviderCatalog) (*Config, error) {
	cfg, err := Load(path, providers...)
	if err == nil {
		err = cfg.Validate()
	}
	return cfg, err
}

// A fault locks the connections it concerns and nothing else, and it outlives loading and saving.
func TestAFaultLocksOnlyItsConnections(t *testing.T) {
	file := strings.Replace(faultsFile, "PATHS", "relative/dir", 1)
	store := faultsStore(t, file)
	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("Load() = %v, want a faulty connection to load", err)
	}
	if !cfg.Faulty("bound") || cfg.Faulty("free") {
		t.Fatalf("faulty: bound %v, free %v", cfg.Faulty("bound"), cfg.Faulty("free"))
	}
	tool := ToolMetadata{ID: "bookstack.pages.list", Effect: EffectRead}
	if got := cfg.ConnectionRefusal("bound", tool, clockNow); got != RefusalInvalid {
		t.Errorf("refusal = %q, want %q", got, RefusalInvalid)
	}
	var faulty *FaultyConnectionError
	if _, err := cfg.Resolve("bound", ""); !errors.As(err, &faulty) {
		t.Errorf("Resolve() = %v, want the connection refused", err)
	}
	if _, err := cfg.Resolve("free", ""); err != nil {
		t.Errorf("Resolve() of the sound connection = %v", err)
	}

}

// Another change is saved next to a fault, the invalid value stays as it was, and its correction ends the lock.
func TestAFaultStaysUntilItIsCorrected(t *testing.T) {
	store := faultsStore(t, strings.Replace(faultsFile, "PATHS", "relative/dir", 1))
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	changed := cfg.Clone()
	changed.Services["other"] = changed.Services["wiki"]
	s := changed.Services["other"]
	s.ID = ""
	changed.Services["other"] = s
	if err := store.Save(changed); err != nil {
		t.Fatalf("Save() = %v", err)
	}
	again, err := store.Load()
	if err != nil || !again.Faulty("bound") || again.Connections["bound"].Paths[0] != "relative/dir" {
		t.Fatalf("after saving: %v, %+v", err, again.Connections["bound"])
	}

	// A rename keeps the fault known; the correction ends the lock.
	if _, err := again.RenameConnection("bound", "renamed"); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(again); err != nil || !again.Faulty("renamed") {
		t.Fatalf("Save() after the rename = %v, faulty %v", err, again.Faulty("renamed"))
	}
	conn := again.Connections["renamed"]
	conn.Paths = []string{"~/dir"}
	again.Connections["renamed"] = conn
	if err := store.Save(again); err != nil || again.Faulty("renamed") {
		t.Fatalf("Save() of the correction = %v, faulty %v", err, again.Faulty("renamed"))
	}
}

// A change cannot bring a fault the configuration did not have.
func TestAChangeBringsNoNewFault(t *testing.T) {
	store := faultsStore(t, strings.Replace(faultsFile, "PATHS", "relative/dir", 1))
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	conn := cfg.Connections["free"]
	conn.Paths = []string{"relative/dir"}
	cfg.Connections["free"] = conn
	if err := cfg.ValidateChange(); err == nil || strings.Contains(err.Error(), "bound") {
		t.Errorf("ValidateChange() = %v, want the new fault alone", err)
	}
	if err := store.Save(cfg); err == nil {
		t.Error("Save() took a new fault")
	}
}

// A faulty service or credential locks every connection that uses it.
func TestAFaultySharedEntryLocksItsConnections(t *testing.T) {
	for name, edit := range map[string][2]string{
		"service":    {"https://wiki.example.invalid", "ftp://wiki.example.invalid"},
		"credential": {"type: keyring", "type: bogus"},
	} {
		t.Run(name, func(t *testing.T) {
			file := strings.Replace(strings.Replace(faultsFile, "PATHS", "~/dir", 1), edit[0], edit[1], 1)
			cfg, err := faultsStore(t, file).Load()
			if err != nil {
				t.Fatal(err)
			}
			if !cfg.Faulty("bound") || !cfg.Faulty("free") {
				t.Errorf("faulty: bound %v, free %v, want both", cfg.Faulty("bound"), cfg.Faulty("free"))
			}
		})
	}
}

// What a save would drop, an unclear identity or reference, and a likely pasted secret still refuse the file.
func TestProblemsThatAreNoFaultRefuseTheFile(t *testing.T) {
	sound := strings.Replace(faultsFile, "PATHS", "~/dir", 1)
	for name, file := range map[string]string{
		"empty paths":     strings.Replace(sound, "paths: [\"~/dir\"]", "paths: []", 1),
		"unknown service": strings.Replace(sound, "service: wiki", "service: absent", 1),
		"pasted secret":   strings.Replace(sound, "type: keyring", "type: keyring\n    values: {token-id: X}", 1),
	} {
		if file == sound {
			t.Fatalf("%s: the replacement did not apply", name)
		}
		if _, err := faultsStore(t, file).Load(); err == nil {
			t.Errorf("%s: Load() took the file", name)
		}
	}
}

const faultsFile = `version: 4
services:
  wiki:
    provider: bookstack
    base_url: https://wiki.example.invalid
credentials:
  reader:
    type: keyring
connections:
  bound:
    service: wiki
    credential: reader
    paths: ["PATHS"]
  free:
    service: wiki
    credential: reader
`

func faultsStore(t *testing.T, file string) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	return NewStore(path, testProviders)
}

// Saving never drops a value that is a fault, which would end the lock without a correction.
func TestAFaultSurvivesSaving(t *testing.T) {
	sound := strings.Replace(faultsFile, "PATHS", "~/dir", 1)
	for _, line := range []string{
		"active_until: next week", "effects: [bogus]", "effects: [read, read]", "targets: [a, a]", "targets: [\"\"]",
		"tools: [github.issues.get]", "tools: [\"bookstack.*.x\"]", "blocked_tools: [nope]", "exclude: [x]",
		"files: {read: [relative]}", "target_labels: {gone: text}", "service_account: a@b",
		"description: " + strings.Repeat("a", maxDescriptionLength+1),
	} {
		t.Run(line[:min(len(line), 30)], func(t *testing.T) {
			store := faultsStore(t, strings.Replace(sound, "    paths: [\"~/dir\"]\n", "    "+line+"\n", 1))
			cfg, err := store.Load()
			if err != nil {
				t.Fatalf("Load() = %v", err)
			}
			before := Problems(cfg.Validate())
			if len(before) == 0 || !cfg.Faulty("bound") {
				t.Fatalf("no fault for %q", line)
			}
			if err := store.Save(cfg); err != nil {
				t.Fatalf("Save() = %v", err)
			}
			again, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			if after := Problems(again.Validate()); len(after) != len(before) || after[0].Code != before[0].Code {
				t.Errorf("faults after saving = %v, want %v", after, before)
			}
		})
	}
}

// An absolute path of Linux or macOS is none on Windows: the connection that brings it is locked there, and the
// file loads on every system.
func TestAnAbsoluteUnixPathLocksOnlyOnWindows(t *testing.T) {
	cfg, err := faultsStore(t, strings.Replace(faultsFile, "PATHS", "/home/person/work", 1)).Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if want := runtime.GOOS == "windows"; cfg.Faulty("bound") != want || cfg.Faulty("free") {
		t.Errorf("faulty: bound %v, free %v, want %v and false", cfg.Faulty("bound"), cfg.Faulty("free"), want)
	}
}

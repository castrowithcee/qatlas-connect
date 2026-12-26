package manage

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

const nextPassphrase = "synthetic-next-phrase"

// Starting over names the folder that keeps the old vault, the credentials without a secret and the unencrypted copies,
// and leaves the configuration and the backups as they are.
func TestStartOverNamesWhatIsKeptAndLost(t *testing.T) {
	w := newMigrateWorld(t, vault.StateLocked)
	seedBackups(t, w.dir, plainCopy, oldCopy)
	backupDir := filepath.Join(w.dir, "backups")
	copies, cfg := treeOf(t, backupDir), treeOf(t, w.path)

	svc := w.service()
	if err := svc.CanStartOver(); err != nil {
		t.Fatalf("CanStartOver() = %v", err)
	}
	done, err := svc.StartOver(t.Context(), nextPassphrase)
	if err != nil || len(done.Folders) != 1 {
		t.Fatalf("StartOver() = %+v, %v", done, err)
	}
	want := StartedOver{Proof: AdminProof{granted: true}, Folders: vault.New(w.dir).EarlierVaults(),
		Credentials: []string{"vault-reader"}, PlainCopies: []string{filepath.Join(backupDir, plainCopy)}}
	if !reflect.DeepEqual(done, want) {
		t.Errorf("StartOver() = %+v, want %+v", done, want)
	}
	if cleanup := svc.RemovePlainCopies(); cleanup.Deleted != 0 {
		t.Errorf("%d copies of the old vault were deleted", cleanup.Deleted)
	}
	if !maps.Equal(treeOf(t, backupDir), copies) || !maps.Equal(treeOf(t, w.path), cfg) {
		t.Error("the configuration or a backup changed")
	}
}

// Only the new passphrase opens the new vault, and the old one still opens the folder.
func TestStartOverKeepsBothVaultsApart(t *testing.T) {
	w := newMigrateWorld(t, vault.StateLocked)
	done, err := w.service().StartOver(t.Context(), nextPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyAdmin(vault.New(w.dir), migratePassphrase); !errors.Is(err, ErrWrongPassphrase) {
		t.Errorf("VerifyAdmin(old passphrase) = %v", err)
	}
	if _, err := VerifyAdmin(vault.New(w.dir), nextPassphrase); err != nil {
		t.Errorf("VerifyAdmin(new passphrase) = %v", err)
	}
	old := t.TempDir()
	if err := os.Rename(done.Folders[0], filepath.Join(old, vault.DirName)); err != nil {
		t.Fatal(err)
	}
	value, found, _, err := vault.New(old).Get("vault-reader", "key-id", func(string) (string, error) { return migratePassphrase, nil })
	if err != nil || !found || value != "synthetic-id" {
		t.Errorf("Get() from the old vault = found %v, %v", found, err)
	}
}

// A configuration that cannot be read does not stop a person from starting over; the result says what is missing.
func TestStartOverWithoutAReadableConfiguration(t *testing.T) {
	w := newMigrateWorld(t, vault.StateLocked)
	if err := os.WriteFile(w.path, []byte("not: [a configuration"), 0o600); err != nil {
		t.Fatal(err)
	}
	done, err := w.service().StartOver(t.Context(), nextPassphrase)
	if err != nil || len(done.Folders) != 1 || done.Warning == "" {
		t.Errorf("StartOver() = %+v, %v, want the folder and a warning", done, err)
	}
}

func TestStartOverRefusalsChangeNothing(t *testing.T) {
	encrypted := newMigrateWorld(t, vault.StateLocked)
	plain := vaulttest.Unencrypted(t, t.TempDir())
	for name, tt := range map[string]struct {
		dir, passphrase string
		can, want       error
	}{
		"empty passphrase": {encrypted.dir, "", nil, ErrEmptyPassphrase},
		"no passphrase":    {plain, nextPassphrase, vault.ErrNoPassphrase, vault.ErrNoPassphrase},
		"no vault":         {t.TempDir(), nextPassphrase, vault.ErrNothingToStartOver, vault.ErrNothingToStartOver},
	} {
		svc := ForVault(config.NewStore(filepath.Join(tt.dir, "config.yaml")), vault.New(tt.dir), connlog.SurfaceTUI, nil).
			WithVaultProcessSupport(false)
		before := treeOf(t, tt.dir)
		if err := svc.CanStartOver(); !errors.Is(err, tt.can) {
			t.Errorf("%s: CanStartOver() = %v, want %v", name, err, tt.can)
		}
		if _, err := svc.StartOver(t.Context(), tt.passphrase); !errors.Is(err, tt.want) {
			t.Errorf("%s: StartOver() = %v, want %v", name, err, tt.want)
		}
		if !maps.Equal(treeOf(t, tt.dir), before) {
			t.Errorf("%s: a file changed", name)
		}
	}
	if _, err := ForVault(nil, nil, connlog.SurfaceTUI, nil).StartOver(t.Context(), nextPassphrase); !errors.Is(err, ErrNoVault) {
		t.Errorf("StartOver() without a vault handle = %v, want ErrNoVault", err)
	}
}

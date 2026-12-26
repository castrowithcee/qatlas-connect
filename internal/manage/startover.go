package manage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// StartedOver is what StartOver did, for the surface to show.
type StartedOver struct {
	// Proof is that of the new passphrase; the vault is unlocked with it, as after CreateVault.
	Proof AdminProof
	// Folders are the directories that keep what was the vault, each still encrypted and opened by its own
	// passphrase. A second one is there where an interrupted attempt had made a new vault already.
	Folders []string
	// Credentials are the names of the credentials of type vault, whose secrets are missing now.
	Credentials []string
	// PlainCopies are unencrypted copies of an earlier vault in the backups directory. RemovePlainCopies deletes
	// them once the new passphrase is given again, and nothing but them may still show the lost secrets.
	PlainCopies []string
	// Warning is the redacted failure of what comes after the new vault, "" for none. It undoes nothing.
	Warning string
}

// CanStartOver returns nil where StartOver has a vault to set aside or an interrupted attempt to finish, so a
// surface asks first and only then for a passphrase. Otherwise it is ErrNoVault,
// vault.ErrNothingToStartOver, vault.ErrNoPassphrase for a vault without a passphrase, or the failure to look. It changes nothing.
func (s *Service) CanStartOver() error {
	v := s.vault()
	if v == nil {
		return ErrNoVault
	}
	return v.CanStartOver()
}

// StartOver begins with an empty vault for a person who lost the passphrase and the recovery key: it ends the vault
// process, moves the vault with its approvals, agent tokens and settings into a directory of its own, removes the
// machine key, and makes an empty vault with newPassphrase. The configuration stays as it is.
//
// It takes no proof, since nobody has one: the surface makes sure that a person asked for it, told that person what
// is lost, and had newPassphrase typed twice. An error leaves the vault in place or a move the next call finishes
// (see vault.Vault.StartOver). It derives keys and waits for the process, so a surface runs it off its event loop.
func (s *Service) StartOver(ctx context.Context, newPassphrase string) (StartedOver, error) {
	if err := s.CanStartOver(); err != nil {
		return StartedOver{}, err
	}
	if newPassphrase == "" {
		return StartedOver{}, ErrEmptyPassphrase
	}
	v := s.vault()
	end := s.vaultProcessEnd(ctx, v)
	stopped := func() error {
		if err := end(); err != nil {
			return fmt.Errorf("the vault process could not be ended, so the vault stays where it is; %s, then try "+
				"again: %w", secret.EndVaultProcess(err), err)
		}
		return nil
	}
	// Ended before the vault's locks are taken, since a call the process runs may wait for them, and looked at
	// again under them, since a call may just have opened the vault with its machine key.
	if err := stopped(); err != nil {
		return StartedOver{}, err
	}
	folders, err := v.StartOver(newPassphrase, stopped)
	if err != nil {
		return StartedOver{}, err
	}
	done := StartedOver{Proof: AdminProof{granted: true}, Folders: folders}
	// Such a call may start its process as late as now. It holds only the earlier key, which opens nothing here.
	if err := end(); err != nil {
		done.Warning = s.redact(fmt.Sprintf("warning: a vault process with the earlier key could not be ended; %s: %v",
			secret.EndVaultProcess(err), err))
	}
	s.tellLost(&done)
	return done, nil
}

// vaultProcessEnd returns what ends the vault process of v as it is on disk now, also once its files moved.
func (s *Service) vaultProcessEnd(ctx context.Context, v *vault.Vault) func() error {
	// v itself may hold the vault open.
	disk := vault.New(filepath.Dir(v.Dir()))
	recipient, err := disk.Recipient()
	if err != nil {
		recipient = ""
	}
	return func() error {
		if !s.processOK {
			return nil
		}
		// Without it no call opens the vault again meanwhile. The move removes it too and tells a failure.
		_ = disk.RemoveMachineKey()
		return vaultproc.End(ctx, v.Dir(), recipient)
	}
}

// tellLost adds to done what the new vault lacks.
func (s *Service) tellLost(done *StartedOver) {
	if s.store == nil {
		return
	}
	cfg, err := s.store.Load()
	if err != nil {
		done.Warning = joinLines(done.Warning, s.redact("warning: the credentials without a secret cannot be named, "+
			"because the configuration cannot be read: "+err.Error()))
	} else {
		for name, cred := range cfg.Credentials {
			if cred.Type == config.CredentialTypeVault {
				done.Credentials = append(done.Credentials, name)
			}
		}
		slices.Sort(done.Credentials)
	}
	backups := filepath.Join(filepath.Dir(s.store.Path()), "backups")
	entries, _ := os.ReadDir(backups)
	for _, e := range entries {
		if isCopyOf(e.Name(), []string{vault.PlainFileName}) {
			done.PlainCopies = append(done.PlainCopies, filepath.Join(backups, e.Name()))
		}
	}
}

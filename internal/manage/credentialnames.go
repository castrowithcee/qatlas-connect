package manage

import (
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// EnvNameTakenError refuses a new credential name from which, for some role, the same environment variable
// is derived as from the name of another credential: set, it would override the stored secrets of both.
type EnvNameTakenError struct{ Name, Other, Variable string }

func (e *EnvNameTakenError) Error() string {
	return fmt.Sprintf("the credential name %q is too close to %q: both map to the environment variable %s; "+
		"choose another name", e.Name, e.Other, e.Variable)
}

// envNameClash compares the credential name, holding cred, with every other credential of cfg. The type is
// not looked at, since it can change while the name stays.
func envNameClash(cfg *config.Config, name string, cred config.Credential) error {
	own := map[string]bool{}
	for _, role := range credentialRoles(cfg, cred) {
		own[secret.DerivedEnvName(name, role)] = true
	}
	for _, other := range sortedNames(cfg.Credentials) {
		if other == name {
			continue
		}
		for _, role := range credentialRoles(cfg, cfg.Credentials[other]) {
			if env := secret.DerivedEnvName(other, role); own[env] {
				return &EnvNameTakenError{Name: name, Other: other, Variable: env}
			}
		}
	}
	return nil
}

// newNameClash checks the names after has and before has not; names that exist already stay usable.
func newNameClash(before, after *config.Config) error {
	for _, name := range sortedNames(after.Credentials) {
		if _, known := before.Credentials[name]; known {
			continue
		}
		if err := envNameClash(after, name, after.Credentials[name]); err != nil {
			return err
		}
	}
	return nil
}

// addCredential is cfg.SetCredential for a new entry.
func addCredential(cfg *config.Config, name string, cred config.Credential) error {
	if err := envNameClash(cfg, name, cred); err != nil {
		return err
	}
	return cfg.SetCredential(name, cred)
}

// renameClash is newNameClash for a rename; it is nil for one the configuration refuses anyway.
func renameClash(cfg *config.Config, kind, old, name string) error {
	if kind != RenameCredential {
		return nil
	}
	renamed := cfg.Clone()
	if _, err := renamed.RenameCredential(old, name); err != nil {
		return nil
	}
	return newNameClash(cfg, renamed)
}

// finishesStopped reports whether plan completes a rename that stopped, which a clashing name must not
// prevent. A keyring key alone proves that only where no other credential could own it.
func finishesStopped(plan *RenamePlan) bool {
	return plan.VaultUnread || plan.resumeEntry || plan.Resumes && !spelledAlike(plan.cfg, plan.New)
}

// spelledAlike reports whether another credential of cfg differs from name only in upper and lower case. A
// system keyring may not tell their keys apart.
func spelledAlike(cfg *config.Config, name string) bool {
	for other := range cfg.Credentials {
		if other != name && strings.EqualFold(other, name) {
			return true
		}
	}
	return false
}

// removeOldKeys removes the keys a committed rename left under the old name, unless a credential's name
// differs from it only in case: removing them could then remove that credential's only secrets.
func (s *Service) removeOldKeys(plan *RenamePlan, roles []string) (warnings []string) {
	for _, role := range roles {
		key := secret.StoreKey(plan.Old, role)
		if spelledAlike(plan.cfg, plan.Old) {
			warnings = append(warnings, keptKeyWarning(key))
			continue
		}
		if _, err := s.secrets.Delete(plan.Old, role); err != nil && !errors.Is(err, secret.ErrNoEntry) {
			warnings = append(warnings, s.redact(fmt.Sprintf("warning: the system keyring still holds the "+
				"old key %s: %v; no credential reads it while none is named %s, remove it with the system's key "+
				"manager", key, err, plan.Old)))
		}
	}
	return warnings
}

// removeKeyringCopies removes the keys under the new name of a reverted rename, only where each still is a
// copy of the old key and cannot be that key itself.
func (s *Service) removeKeyringCopies(plan *RenamePlan) (warnings []string) {
	for _, role := range plan.KeyringRoles {
		key := secret.StoreKey(plan.New, role)
		if spelledAlike(plan.cfg, plan.New) {
			warnings = append(warnings, keptKeyWarning(key))
			continue
		}
		// Checked again, so only a copy of the old key is ever removed.
		copied, err := s.keyringCopy(plan.Old, plan.New, role)
		if err == nil && copied {
			if _, err = s.secrets.Delete(plan.New, role); errors.Is(err, secret.ErrNoEntry) {
				err = nil
			}
		} else if err == nil {
			err = errors.New("it no longer holds the secret of " + secret.StoreKey(plan.Old, role))
		}
		if err != nil {
			warnings = append(warnings, s.redact(fmt.Sprintf("warning: the system keyring key %s was left "+
				"in place: %v; no credential reads it while none is named %s", key, err, plan.New)))
		}
	}
	return warnings
}

func keptKeyWarning(key string) string {
	return fmt.Sprintf("warning: the system keyring key %s was not removed, since the keyring may not tell it "+
		"apart from a key that differs only in upper and lower case; remove it only if the system's key manager "+
		"lists both", key)
}

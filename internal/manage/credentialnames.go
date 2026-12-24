package manage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// EnvNameTakenError refuses a credential name, or a role new to it, from which the same environment variable
// is derived as from another credential: set, it would override the stored secrets of both.
type EnvNameTakenError struct {
	Name, Other, Variable string
	// Existing reports that the name was there before and only its role is new.
	Existing bool
}

func (e *EnvNameTakenError) Error() string {
	if e.Existing {
		return fmt.Sprintf("with this change the credentials %q and %q would both map to the environment "+
			"variable %s; rename one of them first", e.Name, e.Other, e.Variable)
	}
	return fmt.Sprintf("the credential name %q is too close to %q: both map to the environment variable %s; "+
		"choose another name", e.Name, e.Other, e.Variable)
}

// envNameClash compares roles of the credential name with every other credential of cfg. The type is not
// looked at, since it can change while the name stays.
func envNameClash(cfg *config.Config, name string, roles []string) *EnvNameTakenError {
	own := map[string]bool{}
	for _, role := range roles {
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

// newNameClash checks the names and the roles of a name that after has and before has not; what exists
// already stays usable.
func newNameClash(before, after *config.Config) error {
	for _, name := range sortedNames(after.Credentials) {
		roles := slices.Clone(credentialRoles(after, after.Credentials[name]))
		prior, known := before.Credentials[name]
		if known {
			had := credentialRoles(before, prior)
			roles = slices.DeleteFunc(roles, func(role string) bool { return slices.Contains(had, role) })
		}
		if clash := envNameClash(after, name, roles); clash != nil {
			clash.Existing = known
			return clash
		}
	}
	return nil
}

// addCredential is cfg.SetCredential for a new entry.
func addCredential(cfg *config.Config, name string, cred config.Credential) error {
	if clash := envNameClash(cfg, name, credentialRoles(cfg, cred)); clash != nil {
		return clash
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

// keepSharedKey refuses to change the keyring key of name and role while the keyring answers the same for a
// credential whose name differs only in upper and lower case: both may then read this one key. change is what
// did not happen, "removed" or "saved". Renaming the other one always helps; renaming this one would leave the
// key of a field it no longer has.
func (s *Service) keepSharedKey(ctx context.Context, cfg *config.Config, name, role, change string) error {
	for _, other := range sortedNames(cfg.Credentials) {
		if other == name || !strings.EqualFold(other, name) ||
			cfg.Credentials[other].Type != config.CredentialTypeKeyring {
			continue
		}
		mine, held := s.secrets.StoreValue(ctx, name, role)
		switch held {
		case secret.StoreHolds:
		case secret.StoreEmpty, secret.StoreOff:
			return nil
		default:
			return fmt.Errorf("nothing was %s: the system keyring could not say whether %q and %q share the "+
				"%s (%s); try again or rename %q first: %w", change, name, other, role, held, other, secret.ErrUnavailable)
		}
		theirs, state := s.secrets.StoreValue(ctx, other, role)
		if state == secret.StoreEmpty || state == secret.StoreHolds && theirs != mine {
			continue
		}
		return fmt.Errorf("nothing was %s: the system keyring may keep one %s for both %q and %q, whose "+
			"names differ only in upper and lower case; rename %q first", change, role, name, other, other)
	}
	return nil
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

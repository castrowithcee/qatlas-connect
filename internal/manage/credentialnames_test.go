package manage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// foldedSecrets is a system keyring that does not tell upper and lower case apart.
type foldedSecrets struct{ *fakeSecrets }

func (f foldedSecrets) Set(credential, role, value string) error {
	return f.fakeSecrets.Set(strings.ToLower(credential), role, value)
}

func (f foldedSecrets) Delete(credential, role string) ([]secret.Source, error) {
	return f.fakeSecrets.Delete(strings.ToLower(credential), role)
}

func (f foldedSecrets) StoreValue(ctx context.Context, credential, role string) (string, secret.StoreState) {
	return f.fakeSecrets.StoreValue(ctx, strings.ToLower(credential), role)
}

func (w renameWorld) foldedService() (*Service, *fakeSecrets) {
	keys := newFakeSecrets()
	keys.entries["mail-key.api-key"] = "syn-mail"
	svc := w.keyringService(keys)
	svc.secrets = foldedSecrets{keys}
	return svc, keys
}

func wantClash(t *testing.T, err error, other string) {
	t.Helper()
	var clash *EnvNameTakenError
	if !errors.As(err, &clash) || clash.Other != other {
		t.Errorf("error = %v, want a clash with %q", err, other)
	}
}

func TestANewNameThatSharesAVariableIsRefused(t *testing.T) {
	for _, kind := range []string{config.CredentialTypeKeyring, config.CredentialTypeEnv} {
		f := newCredentialFixture(t)
		_, err := f.svc.CreateCredential(grantedProof(t), f.cfg, f.rev, f.newCredential("wiki", "Reader", kind))
		wantClash(t, err, "reader")
		if !IsInputError(err) || len(f.secrets.entries) != 0 {
			t.Errorf("%s: input error = %v, keyring = %v", kind, IsInputError(err), f.secrets.entries)
		}
	}
	f := newCredentialFixture(t)
	edited := f.cfg.Clone()
	if err := edited.SetCredential("Reader", config.Credential{Provider: "wiki", Type: config.CredentialTypeKeyring}); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.SaveConfig(grantedProof(t), f.cfg, edited, f.rev)
	wantClash(t, err, "reader")
	_, err = f.svc.SavePayload(grantedProof(t), PayloadSave{Previous: f.cfg, Base: f.rev, Candidate: edited, Name: "Reader"})
	wantClash(t, err, "reader")
	_, err = BuildConnectionCandidate(f.cfg, ConnectionDraft{Provider: "wiki", Service: "site", NewService: true,
		BaseURL: "https://site.example.test", Credential: "Reader", NewCredential: true,
		Storage: config.CredentialTypeKeyring}, StageCredential)
	wantClash(t, err, "reader")
}

func TestDifferentNameAndRolePairsCanShareAVariable(t *testing.T) {
	cfg := config.New()
	if err := cfg.SetCredential("a", config.Credential{Forward: true, Fields: []string{"b_c"}}); err != nil {
		t.Fatal(err)
	}
	wantClash(t, envNameClash(cfg, "a-b", []string{"c"}), "a")
	if err := envNameClash(cfg, "a-b", []string{"d"}); err != nil {
		t.Errorf("unrelated field: %v", err)
	}
}

func TestRenameRefusesANameThatSharesAVariable(t *testing.T) {
	w := newRenameWorld(t)
	svc := w.keyringService(newFakeSecrets())
	_, err := svc.PlanRename(RenameCredential, "mail-key", "Vault_Reader", true)
	wantClash(t, err, "vault-reader")
}

func TestARenameInCaseOnlyKeepsTheSecret(t *testing.T) {
	for _, mode := range []string{"rename", "finish", "revert"} {
		w := newRenameWorld(t)
		svc, keys := w.foldedService()
		if mode != "rename" {
			stopBeforeCommit(t, svc, "mail-key", "Mail-Key")
		}
		plan, err := svc.PlanRename(RenameCredential, "mail-key", "Mail-Key", true)
		if mode == "revert" {
			plan, err = svc.PlanRevertRename("mail-key", "Mail-Key", true)
		}
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if _, err := svc.Rename(context.Background(), grantedProof(t), plan); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if keys.entries["mail-key.api-key"] != "syn-mail" {
			t.Errorf("%s: keyring = %v, the secret is gone", mode, keys.entries)
		}
	}
}

func TestExistingNamesThatDifferInCaseLoadAndKeepTheirSharedKey(t *testing.T) {
	w := newRenameWorld(t)
	store := config.NewStore(w.path, setupCatalog{})
	cfg := w.load(t)
	if err := cfg.SetCredential("Mail-Key", config.Credential{Type: config.CredentialTypeKeyring}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	w.load(t)
	svc, keys := w.foldedService()
	plan, err := svc.PlanRename(RenameCredential, "Mail-Key", "other", true)
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Rename(context.Background(), grantedProof(t), plan)
	if err != nil || len(res.Warnings) != 1 {
		t.Fatalf("Rename() = %+v, %v", res, err)
	}
	if keys.entries["mail-key.api-key"] != "syn-mail" {
		t.Errorf("keyring = %v, the other credential's secret is gone", keys.entries)
	}
}

func TestADeletedSecretIsNeverThatOfACredentialSpelledAlike(t *testing.T) {
	const role = config.RoleRefreshToken
	for _, tt := range []struct {
		name          string
		folded        bool
		entries, left map[string]string
		refused       bool
	}{
		{"one shared key", true, map[string]string{"lonely": consentRefresh}, map[string]string{"lonely": consentRefresh}, true},
		{"two keys", false, map[string]string{"lonely": "syn-other", "Lonely": consentRefresh}, map[string]string{"lonely": "syn-other"}, false},
		{"only its own key", false, map[string]string{"Lonely": consentRefresh}, nil, false},
	} {
		f := newConsentFixture(t)
		cfg := mustLoad(t, f.svc)
		twin := cfg.Credentials["lonely"]
		twin.ID = ""
		if err := cfg.SetCredential("Lonely", twin); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.store.Save(cfg); err != nil {
			t.Fatal(err)
		}
		for name, value := range tt.entries {
			f.secrets.entries[name+"."+role] = value
		}
		f.secrets.entries["Lonely."+config.RoleClientID] = consentClientID
		if tt.folded {
			f.svc.secrets = foldedSecrets{f.secrets}
		}
		cfg, rev, err := f.svc.Load()
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.svc.DeleteCredential(context.Background(), grantedProof(t), cfg, rev, "Lonely")
		if (err != nil) != tt.refused || (f.endpoints.sent("/revoke") == nil) != tt.refused {
			t.Errorf("%s: DeleteCredential() = %v, revoked = %v", tt.name, err, f.endpoints.sent("/revoke") != nil)
		}
		for _, name := range []string{"lonely", "Lonely"} {
			if got := f.secrets.entries[name+"."+role]; got != tt.left[name] {
				t.Errorf("%s: %s holds %q, want %q", tt.name, name, got, tt.left[name])
			}
		}
	}
}

func TestASavedSecretNeverReplacesThatOfACredentialSpelledAlike(t *testing.T) {
	const role = "token-id"
	for _, tt := range []struct {
		name          string
		folded, fails bool
		entries, want map[string]string
		refused       bool
	}{
		{"one shared key", true, false, map[string]string{"reader": "syn-old"}, map[string]string{"reader": "syn-old"}, true},
		{"no answer", false, true, map[string]string{"reader": "syn-old"}, map[string]string{"reader": "syn-old"}, true},
		{"two keys", false, false, map[string]string{"reader": "syn-old", "Reader": "syn-own"},
			map[string]string{"reader": "syn-old", "Reader": "syn-new"}, false},
		{"none of its own yet", false, false, map[string]string{"reader": "syn-old"},
			map[string]string{"reader": "syn-old", "Reader": "syn-new"}, false},
		{"none stored yet", true, false, nil, map[string]string{"reader": "syn-new"}, false},
	} {
		for _, way := range []string{"SetSecret", "CommitSecrets"} {
			f, cfg, rev := newTwinFixture(t)
			for name, value := range tt.entries {
				f.secrets.entries[name+"."+role] = value
			}
			if tt.folded {
				f.svc.secrets = foldedSecrets{f.secrets}
			}
			if tt.fails {
				f.secrets.readErr[role] = errors.New("locked")
			}
			var err error
			if way == "SetSecret" {
				_, err = f.svc.SetSecret(context.Background(), grantedProof(t), cfg, SecretWrite{Name: "Reader",
					Entry: cfg.Credentials["Reader"], Role: role, Value: "syn-new"})
			} else {
				err = f.svc.CommitSecrets(grantedProof(t), cfg, rev, "Reader", false, []string{role}, map[string]string{role: "syn-new"}, nil)
			}
			if tt.refused {
				wantSharedKeyRefusal(t, tt.name+", "+way, err)
			} else if err != nil {
				t.Errorf("%s, %s: %v", tt.name, way, err)
			}
			for _, name := range []string{"reader", "Reader"} {
				if got := f.secrets.entries[name+"."+role]; got != tt.want[name] {
					t.Errorf("%s, %s: %s holds %q, want %q", tt.name, way, name, got, tt.want[name])
				}
			}
		}
	}
}

func TestOneCommitNeverStoresTwoSecretsUnderOneKey(t *testing.T) {
	const role = "token-id"
	for _, folded := range []bool{true, false} {
		f, cfg, rev := newTwinFixture(t)
		if folded {
			f.svc.secrets = foldedSecrets{f.secrets}
		}
		var sets []secretSet
		for _, name := range []string{"Reader", "reader"} {
			sets = append(sets, secretSet{credential: name, roles: []string{role}, values: map[string]string{role: "syn-" + name}})
		}
		err := f.svc.commitSecretSets(cfg, rev, sets, nil, nil)
		if folded && (err == nil || !strings.Contains(err.Error(), "rename one of them") || len(f.secrets.entries) != 0) {
			t.Errorf("one key: error = %v, keyring = %v, want a refusal that leaves nothing", err, f.secrets.entries)
		}
		if !folded && (err != nil || len(f.secrets.entries) != 2) {
			t.Errorf("two keys: error = %v, keyring = %v", err, f.secrets.entries)
		}
	}
}

// newTwinFixture is newCredentialFixture with a saved credential Reader next to reader.
func newTwinFixture(t *testing.T) (*credentialFixture, *config.Config, config.Revision) {
	t.Helper()
	f := newCredentialFixture(t)
	twin := f.cfg.Clone()
	if err := twin.SetCredential("Reader", config.Credential{Provider: "wiki", Type: config.CredentialTypeKeyring}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Save(twin); err != nil {
		t.Fatal(err)
	}
	cfg, rev, err := f.svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	return f, cfg, rev
}

func wantSharedKeyRefusal(t *testing.T, label string, err error) {
	t.Helper()
	for _, part := range []string{"nothing was saved", `"Reader"`, `"reader"`, `rename "reader" first`} {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("%s: error = %v, want it to contain %s", label, err, part)
		}
	}
}

func TestAKeyringThatDoesNotAnswerLosesNothing(t *testing.T) {
	f := newCredentialFixture(t)
	if err := f.cfg.SetCredential("Reader", config.Credential{Provider: "wiki", Type: config.CredentialTypeKeyring}); err != nil {
		t.Fatal(err)
	}
	f.secrets.entries["reader.token-id"] = "syn"
	f.secrets.readErr["token-id"] = errors.New("locked")
	if _, err := f.svc.DeleteSecret(context.Background(), grantedProof(t), f.cfg, f.write("reader", "token-id", "", ApprovalNone)); !errors.Is(err, secret.ErrUnavailable) {
		t.Errorf("DeleteSecret() = %v, want ErrUnavailable", err)
	}
	if f.secrets.entries["reader.token-id"] != "syn" {
		t.Error("the secret is gone")
	}
}

func TestARemovedFieldKeepsAKeySharedWithACredentialSpelledAlike(t *testing.T) {
	f := newCredentialFixture(t)
	forward := func(fields ...string) config.Credential {
		return config.Credential{Type: config.CredentialTypeKeyring, Forward: true, Fields: fields}
	}
	twin := f.cfg.Clone()
	if err := twin.SetCredential("Shared", forward("user", "pass")); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Save(twin); err != nil {
		t.Fatal(err)
	}
	cfg, rev, err := f.svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	f.secrets.entries["shared.pass"] = "syn-pass"
	f.svc.secrets = foldedSecrets{f.secrets}
	edited := cfg.Clone()
	cred := edited.Credentials["Shared"]
	cred.Fields = []string{"user"}
	if err := edited.SetCredential("Shared", cred); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.SavePayload(grantedProof(t), PayloadSave{Previous: cfg, Base: rev, Candidate: edited, Name: "Shared", Editing: "Shared"})
	if err != nil || len(res.Leftover) != 1 || !strings.Contains(res.Leftover[0], `rename "shared" first`) {
		t.Errorf("SavePayload() = %+v, %v, want pass left over", res, err)
	}
	if f.secrets.entries["shared.pass"] != "syn-pass" {
		t.Error("the other credential's secret is gone")
	}

	// The way the warning names.
	plan, err := f.svc.PlanRename(RenameCredential, "shared", "other", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Rename(t.Context(), grantedProof(t), plan); err != nil {
		t.Fatal(err)
	}
	addFieldAndRemoveIt(t, f.svc, "Shared", "pass")
	if _, still := f.secrets.entries["shared.pass"]; still || f.secrets.entries["other.pass"] != "syn-pass" {
		t.Errorf("keyring = %v, want the removed value gone and the renamed credential's kept", f.secrets.entries)
	}
}

func TestANewRoleThatSharesAVariableIsRefused(t *testing.T) {
	f := newCredentialFixture(t)
	twin := f.cfg.Clone()
	if err := twin.SetCredential("Reader", config.Credential{Provider: "mail", Type: config.CredentialTypeKeyring}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Save(twin); err != nil {
		t.Fatal(err)
	}
	cfg, rev, err := f.svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	switched := cfg.Clone()
	cred := switched.Credentials["Reader"]
	cred.Provider = "wiki"
	if err := switched.SetCredential("Reader", cred); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.SaveConfig(grantedProof(t), cfg, switched, rev)
	wantClash(t, err, "reader")
	_, err = f.svc.SavePayload(grantedProof(t), PayloadSave{Previous: cfg, Base: rev, Candidate: switched, Name: "Reader"})
	wantClash(t, err, "reader")

	// Roles that clash already stay usable.
	if err := f.store.Save(switched); err != nil {
		t.Fatal(err)
	}
	cfg, rev, err = f.svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SaveConfig(grantedProof(t), cfg, cfg.Clone(), rev); err != nil {
		t.Errorf("saving an unchanged clash: %v", err)
	}
}

const twinImport = `format: qatlas-config-export
format_version: 1
credentials:
    one-key:
        type: keyring
    One_Key:
        type: keyring
`

func TestImportRefusesNamesThatShareAVariable(t *testing.T) {
	file := filepath.Join(t.TempDir(), "export.yaml")
	if err := os.WriteFile(file, []byte(twinImport), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"within the file":    "",
		"against the target": "version: 4\ncredentials:\n    one.key:\n        type: keyring\n",
	} {
		w := newTransferWorld(t, target)
		if _, err := w.svc.PlanImport(file, ImportModeMerge); err == nil ||
			!strings.Contains(err.Error(), "too close to") {
			t.Errorf("%s: PlanImport() = %v, want a refusal", name, err)
		}
	}
	for _, mode := range []ImportMode{ImportModeMerge, ImportModeOverwrite} {
		w := newTransferWorld(t, strings.Replace(twinImport, "format: qatlas-config-export\nformat_version: 1", "version: 4", 1))
		if _, err := w.svc.ApplyImport(grantedProof(t), mustPlan(t, w, file, mode)); err != nil {
			t.Errorf("%s over the same names: %v", mode, err)
		}
	}
}

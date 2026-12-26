package manage

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/output"
)

// Every exported method of Service stands in exactly one of the lists below or has a probe in proofProbes.

// proofReads change nothing on disk and hand out no secret.
var proofReads = []string{
	"CanBrowseTargets", "CanStartOver", "CheckRollback", "CheckServer", "CheckServerAddress", "ForwardBinding", "ForwardOpen", "Load",
	"NewConfig", "OpenRequests", "Path", "PlanAdopt", "PlanFinding", "PlanImport", "PlanImportFile", "PlanRename", "PlanRevertRename",
	"PreviewExport",
	"PreviewRequestDecision", "Revision", "RevisionOf",
	"WithConnectionCheck", "WithConsentSource", "WithRequests", "WithSecrets", "WithServerLookup", "WithTargetSource", "WithVaultProcessSupport",
}

// proofExceptions write without a proof, each for its reason.
var proofExceptions = map[string]string{
	"MigrateSchema":           "every program start migrates the configuration, also without a person",
	"PrepareSettingsTakeover": "it only offers the values an unlock takes over from the configuration",
	"Rollback":                "it goes back to an older program and the configuration that one reads",
	"LockVaultProcess":        "locking only takes access away",
	"OpenWithMachineKey": "no person is there to give a proof: the vault's own setting opens it, for its process, and " +
		"the unlock only stores the rotated tokens that waited for it",
	"HandOverNewVault":         "it only hands over the vault this process unlocked itself, and writes nothing",
	"FollowKeyMove":            "it replaces a vault process that holds the vault's earlier key",
	"ReplaceEarlierKeyProcess": "it replaces a vault process that holds the vault's earlier key",
	"TestConnection":           "it reads the provider and writes only the entry of the test into the log",
	"NewRecoveryKey":           "it takes the passphrase itself, which an admin session does not stand in for",
	"RemoveRecoveryKey":        "it takes the passphrase itself, which an admin session does not stand in for",
	"StartOver":                "nobody has the passphrase any more; it opens nothing, and a person at a surface confirms it",
	"ResetPassphrase":          "the recovery key stands in for the forgotten passphrase, and it gives no proof",
}

// proofByVault carry their proof with the vault: they write only once it says that a person set or gave its
// passphrase in this process.
var proofByVault = []string{"RemovePlainCopies"}

// proofProbe calls one method, with arguments it carries out, over an encrypted vault unlocked in this process.
type proofProbe struct {
	// dirs hold everything the method could write; stored is what stands in for the system keyring.
	dirs   []string
	stored map[string]string
	// writes says that the call changes one of them once it has a proof.
	writes bool
	call   func(AdminProof) error
}

var proofProbes = map[string]func(*testing.T) proofProbe{
	"DecideRequest": func(t *testing.T) proofProbe {
		w := newDecisionWorld(t, true)
		id := w.request("listed", "wiki.pages.update")
		return proofProbe{dirs: []string{w.dir}, writes: true, call: func(proof AdminProof) error {
			_, err := w.svc.DecideRequest(t.Context(), proof, RequestDecision{
				RequestSelection: RequestSelection{Request: id}, Action: RequestAccept})
			return err
		}}
	},
	"SaveTemporaryTools": func(t *testing.T) proofProbe {
		w := newDecisionWorld(t, true)
		return proofProbe{dirs: []string{w.dir}, writes: true, call: func(proof AdminProof) error {
			cfg, rev, err := w.svc.Load()
			if err == nil {
				_, err = w.svc.SaveTemporaryTools(proof, cfg, rev, "listed",
					TemporaryEdit{Tool: "wiki.pages.update", Span: time.Hour})
			}
			return err
		}}
	},
	"CloseConnectionRequest": func(t *testing.T) proofProbe {
		w := newDecisionWorld(t, true)
		id := w.createRequest("docs", "wiki.pages.get")
		w.saveConnection("docs-mine")
		return proofProbe{dirs: []string{w.dir}, writes: true, call: func(proof AdminProof) error {
			_, err := w.tui().CloseConnectionRequest(proof, id, "docs-mine")
			return err
		}}
	},
	"ListTargets": targetProbe(func(ctx context.Context, s *Service, proof AdminProof) error {
		_, _, err := s.ListTargets(ctx, proof, "docs", config.TargetListRequest{Kind: "space"})
		return err
	}),
	"ListDraftTargets": targetProbe(func(ctx context.Context, s *Service, proof AdminProof) error {
		_, _, err := s.ListDraftTargets(ctx, proof, vaultDraft(), config.TargetListRequest{Kind: "space"})
		return err
	}),
	"ResolveTargetURL": targetProbe(func(ctx context.Context, s *Service, proof AdminProof) error {
		_, _, err := s.ResolveTargetURL(ctx, proof, "docs", "https://wiki.example.test/x")
		return err
	}),
	"ResolveDraftTargetURL": targetProbe(func(ctx context.Context, s *Service, proof AdminProof) error {
		_, _, err := s.ResolveDraftTargetURL(ctx, proof, vaultDraft(), "https://wiki.example.test/x")
		return err
	}),
	"StartConsent": consentProbe(false, func(ctx context.Context, s *Service, proof AdminProof) error {
		c, err := s.StartConsent(ctx, proof, "cred")
		if err == nil {
			c.Close()
		}
		return err
	}),
	"StartConsentAt": consentProbe(false, func(ctx context.Context, s *Service, proof AdminProof) error {
		c, err := s.StartConsentAt(ctx, proof, "cred", ConsentReturn{Redirect: returnRedirect, Holds: func() bool { return true }})
		if err == nil {
			c.Close()
		}
		return err
	}),
	"RevokeConsent": consentProbe(true, func(ctx context.Context, s *Service, proof AdminProof) error {
		_, err := s.RevokeConsent(ctx, proof, "cred")
		return err
	}),
}

type proofCall func(context.Context, *Service, AdminProof) error

func targetProbe(call proofCall) func(*testing.T) proofProbe {
	return func(t *testing.T) proofProbe {
		v := draftVault(t)
		f := newBrowseFixture(t, v)
		f.list = func(config.TargetListRequest) (config.TargetPage, error) { return config.TargetPage{}, nil }
		f.url = func(string, string) ([]config.TargetEntry, error) { return []config.TargetEntry{spaceEntry("B")}, nil }
		// A read is logged, which is what it writes.
		return proofProbe{dirs: []string{filepath.Dir(f.path), filepath.Dir(v.Dir())}, writes: true,
			call: func(proof AdminProof) error { return call(t.Context(), f.svc, proof) }}
	}
}

func consentProbe(writes bool, call proofCall) func(*testing.T) proofProbe {
	return func(t *testing.T) proofProbe {
		f := newConsentFixture(t)
		f.secrets.entries["cred."+config.RoleRefreshToken] = consentRefresh
		f.secrets.vault = draftVault(t)
		return proofProbe{dirs: []string{f.dir, filepath.Dir(f.secrets.vault.Dir())}, stored: f.secrets.entries,
			writes: writes, call: func(proof AdminProof) error { return call(t.Context(), f.svc, proof) }}
	}
}

// state is everything the probed call could have written.
func (p proofProbe) state(t *testing.T) []map[string]string {
	t.Helper()
	out := []map[string]string{maps.Clone(p.stored)}
	for _, dir := range p.dirs {
		out = append(out, treeOf(t, dir))
	}
	return out
}

// refusedForProof reports whether err carries the code admin-required, in any of the core's error types.
func refusedForProof(err error) bool {
	var target *TargetChoiceError
	var decision *RequestDecisionError
	var consent *ConsentError
	switch {
	case errors.As(err, &target):
		return target.Code == string(output.CodeAdminRequired)
	case errors.As(err, &decision):
		return decision.Code == RequestCodeAdminRequired
	case errors.As(err, &consent):
		return consent.Reason == ConsentAdminRequired
	}
	return application.ErrorCode(err) == output.CodeAdminRequired
}

func takesProof(fn reflect.Type) bool {
	for i := range fn.NumIn() {
		if fn.In(i) == reflect.TypeFor[AdminProof]() {
			return true
		}
	}
	return false
}

func TestEveryManagingMethodDemandsAnAdminProof(t *testing.T) {
	service := reflect.TypeFor[*Service]()
	listed := map[string]int{}
	for _, name := range slices.Concat(proofReads, proofByVault, slices.Collect(maps.Keys(proofExceptions)),
		slices.Collect(maps.Keys(proofProbes))) {
		listed[name]++
		if _, ok := service.MethodByName(name); !ok {
			t.Errorf("%s is listed, but Service has no such method", name)
		}
	}
	for i := range service.NumMethod() {
		name, takes := service.Method(i).Name, takesProof(service.Method(i).Type)
		switch _, probed := proofProbes[name]; {
		case listed[name] == 0:
			t.Errorf("Service.%s is new here: let it take an AdminProof, check it with demandProof before anything is "+
				"written, and add a probe; a method that only reads goes to proofReads", name)
		case listed[name] > 1:
			t.Errorf("Service.%s stands in more than one list", name)
		case takes && !probed:
			t.Errorf("Service.%s takes a proof: remove it from its list and add a probe", name)
		}
	}
	for name, probe := range proofProbes {
		t.Run(name, func(t *testing.T) { probeProof(t, probe) })
	}
}

// probeProof checks that the method refuses an empty proof and leaves every file as it was, and that the same
// call goes through with a proof, so the refusal was about nothing else and a write would have been seen.
func probeProof(t *testing.T, probe func(*testing.T) proofProbe) {
	p := probe(t)
	before := p.state(t)
	if err := p.call(AdminProof{}); !refusedForProof(err) {
		t.Errorf("without a proof: %v, want admin-required", err)
	}
	if !reflect.DeepEqual(p.state(t), before) {
		t.Error("the call without a proof wrote something")
	}
	if err := p.call(grantedProof(t)); err != nil {
		t.Errorf("with a proof: %v", err)
	}
	if changed := !reflect.DeepEqual(p.state(t), before); changed != p.writes {
		t.Errorf("the call with a proof changed something: %v, want %v", changed, p.writes)
	}
}

func TestRemovePlainCopiesNeedsTheVaultsOwnProof(t *testing.T) {
	w := newMigrateWorld(t, vault.StateLocked)
	seedBackups(t, w.dir, plainCopy)
	v := vault.New(w.dir)
	svc := ForVault(config.NewStore(w.path, setupCatalog{}), v, "cli", nil)
	before := treeOf(t, w.dir)
	if got := svc.RemovePlainCopies(); got != (CopyCleanup{}) || !reflect.DeepEqual(treeOf(t, w.dir), before) {
		t.Fatalf("without the vault's proof = %+v, want nothing deleted", got)
	}
	if _, err := v.Unlock(migratePassphrase); err != nil {
		t.Fatal(err)
	}
	if got := svc.RemovePlainCopies(); got != (CopyCleanup{Deleted: 1}) {
		t.Fatalf("with the vault's proof = %+v, want the plain copy deleted", got)
	}
	wantBackups(t, w.dir, false, plainCopy)
}

// OpenWithMachineKey is an exception only as long as a caller can neither hand it something to store nor get a
// secret from it, and as long as nothing but the vault's own setting opens the vault.
func TestOpenWithMachineKeyFollowsOnlyTheVaultsSetting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if got, want := reflect.TypeOf((*Service).OpenWithMachineKey),
		reflect.TypeFor[func(*Service, context.Context, *vaultproc.Client) bool](); got != want {
		t.Fatalf("OpenWithMachineKey is a %v, want %v", got, want)
	}
	w := newMigrateWorld(t, vault.StateLocked)
	v := vault.New(w.dir)
	client, err := vaultproc.ProcessClientOf(v)
	if err != nil {
		t.Fatal(err)
	}
	before := []map[string]string{treeOf(t, w.dir), treeOf(t, home)}
	svc := ForVault(config.NewStore(w.path, setupCatalog{}), v, connlog.SurfaceCLI, nil)
	if svc.OpenWithMachineKey(t.Context(), client) {
		t.Fatal("OpenWithMachineKey() opened a vault its settings do not keep unlocked")
	}
	if state, err := v.State(); err != nil || state != vault.StateLocked {
		t.Fatalf("State() = %v, %v, want the vault locked", state, err)
	}
	if after := []map[string]string{treeOf(t, w.dir), treeOf(t, home)}; !reflect.DeepEqual(after, before) {
		t.Fatal("OpenWithMachineKey() wrote something for a vault its settings do not keep unlocked")
	}
}

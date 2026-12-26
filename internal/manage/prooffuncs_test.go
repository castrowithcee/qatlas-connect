package manage

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultmigrate"
)

// Every exported function and method outside Service that can reach the configuration, a secret store or the
// vault stands in exactly one of the lists below or has a probe in funcProbes. It can reach one when its
// receiver or a parameter is, or holds, such a handle.

// funcReads change nothing on disk and hand out no secret.
var funcReads = []string{
	"AdminRequired", "AdminTimeout", "BeforeFirstSecret", "BeginAdmin", "BuildConnectionCandidate", "CertificateConsentFor",
	"ConnectionCandidate.MissingSecret", "ConnectionCandidate.StoresSecrets", "Consent.Deadline", "Consent.Link",
	"CredentialLeftovers", "FirstSecret.Expected", "FirstSecret.Made", "HeldInVault", "KeepUnlocked", "MaxUnlock", "NeedsPassphraseOffer", "NewKeyHold",
	"ReadOpenApprovals", "RenameFindings", "RoleState", "SettingsTakeover.Ask", "SnapshotApprovals", "StartOverInterrupted", "VaultKept",
	"VaultMissing", "VaultOnDisk", "VaultRolesOf", "VaultStateOf",
}

// funcSources check or set the vault's passphrase themselves, which is where a proof comes from.
var funcSources = []string{
	"ChangePassphrase", "CreateVault", "EncryptVault", "UnlockForVaultProcess", "VerifyAdmin", "VerifyPassphrase",
}

// funcExceptions change something without a proof, each for its reason.
var funcExceptions = map[string]string{
	"New":                      "it only builds the service",
	"ForVault":                 "it only builds the service",
	"ReplaceEarlierKeyProcess": "it replaces a vault process that holds the vault's earlier key",
	"KeyHold.Begin":            "it only marks a passphrase check in this process",
	"KeyHold.Unlocked":         "it only notes an unlock in this process",
	"KeyHold.Enforce":          "it only forgets the key, which takes access away",
	"Consent.Paste":            "the consent carries the proof it was started with",
	"Consent.Answer":           "the consent carries the proof it was started with",
	"Consent.Wait":             "the consent carries the proof it was started with",
	"Consent.Close":            "it only ends the consent",
}

var funcProbes = map[string]func(*testing.T) proofProbe{
	"OpenApprovals.Approve": approvalProbe(func(w approvalWorld, cfg *config.Config, proof AdminProof) error {
		shown, err := ReadOpenApprovals(cfg, w.v)
		if err != nil {
			return err
		}
		_, _, err = shown.Approve(proof, cfg, w.v)
		return err
	}),
	"ApproveAfterChange": approvalProbe(func(w approvalWorld, cfg *config.Config, proof AdminProof) error {
		return ApproveAfterChange(proof, w.v, ApprovalSnapshot{}, cfg, "a", ApprovalDirectOnly).ApproveErr
	}),
	"ApproveConsented": approvalProbe(func(w approvalWorld, cfg *config.Config, proof AdminProof) error {
		return ApproveConsented(proof, w.v, SnapshotApprovals(w.v, w.base), cfg, CertificateConsent{}).ApproveErr
	}),
	"ApproveOnEncrypt": approvalProbe(func(w approvalWorld, cfg *config.Config, proof AdminProof) error {
		load := func() (*config.Config, error) { return cfg, nil }
		return ApproveOnEncrypt(context.Background(), proof, w.v, load).ApproveErr
	}),
	"ApproveConnections": approvalProbe(func(w approvalWorld, cfg *config.Config, proof AdminProof) error {
		_, err := ApproveConnections(proof, cfg, w.v, []string{"a"})
		return err
	}),
	"RevokeApprovals": approvalProbe(func(w approvalWorld, _ *config.Config, proof AdminProof) error {
		_, err := RevokeApprovals(proof, w.v, []string{"a"})
		return err
	}),
	"CreateToken": approvalProbe(func(w approvalWorld, _ *config.Config, proof AdminProof) error {
		_, err := CreateToken(proof, w.v, "ci", []string{"a"}, nil)
		return err
	}),
	"RevokeToken": func(t *testing.T) proofProbe {
		w := newApprovalWorld(t)
		if _, err := w.v.CreateToken("ci", []string{"a"}, nil); err != nil {
			t.Fatal(err)
		}
		return proofProbe{dirs: []string{filepath.Dir(w.v.Dir())}, writes: true,
			call: func(proof AdminProof) error { return RevokeToken(proof, w.v, "ci") }}
	},
	"SetUpdateBehaviour": approvalProbe(func(w approvalWorld, _ *config.Config, proof AdminProof) error {
		return SetUpdateBehaviour(proof, w.v, vault.UpdateLock)
	}),
	"WriteMigration": saveProbe(func(w *saveWorld, proof AdminProof) error {
		plan := []vaultmigrate.Entry{{Name: "reader", Role: "token-id", Value: "synthetic-migrated"}}
		return WriteMigration(proof, w.v, w.cfg, plan, nil)
	}),
	"SwitchMigrated": saveProbe(func(w *saveWorld, proof AdminProof) error {
		return SwitchMigrated(proof, w.v, w.store, w.cfg.Clone(), w.rev, []string{"reader"})
	}),
	"SettingsTakeover.Apply": func(t *testing.T) proofProbe {
		svc, v, path := takeoverFixture(t, true)
		take, _, err := svc.PrepareSettingsTakeover()
		if err != nil || take == nil {
			t.Fatalf("PrepareSettingsTakeover() = %v, %v", take, err)
		}
		return proofProbe{dirs: []string{filepath.Dir(path), filepath.Dir(v.Dir())}, writes: true,
			call: func(proof AdminProof) error {
				_, err := take.Apply(proof, true)
				return err
			}}
	},
}

// approvalProbe is the probe of a function that changes approvals, over a configuration that opens "a".
func approvalProbe(call func(approvalWorld, *config.Config, AdminProof) error) func(*testing.T) proofProbe {
	return func(t *testing.T) proofProbe {
		w := newApprovalWorld(t)
		cfg := w.base.Clone()
		widen(cfg, "a")
		return proofProbe{dirs: []string{filepath.Dir(w.v.Dir())}, writes: true,
			call: func(proof AdminProof) error { return call(w, cfg, proof) }}
	}
}

// The probes of the methods of Service that approve, export, rename and import.
func init() {
	maps.Copy(proofProbes, map[string]func(*testing.T) proofProbe{
		"ApproveSaved": approvalProbe(func(w approvalWorld, cfg *config.Config, proof AdminProof) error {
			svc := New(config.NewStore(filepath.Join(w.v.Dir(), "config.yaml")), nil, connlog.SurfaceTUI, nil)
			return svc.ApproveSaved(proof, w.v, SnapshotApprovals(w.v, w.base), cfg, "a").ApproveErr
		}),
		"ApproveImport": approvalProbe(func(w approvalWorld, cfg *config.Config, proof AdminProof) error {
			svc := ForVault(config.NewStore(filepath.Join(w.v.Dir(), "config.yaml")), w.v, connlog.SurfaceCLI, nil)
			return svc.ApproveImport(context.Background(), proof,
				ImportResult{saved: cfg, Connections: []string{"a"}}, ApprovalDirectOnly).Err
		}),
		"ApplyImport": saveProbe(func(w *saveWorld, proof AdminProof) error {
			_, err := w.svc.ApplyImport(proof, w.importPlan())
			return err
		}),
		"ApplyImportWith": saveProbe(func(w *saveWorld, proof AdminProof) error {
			_, err := w.svc.ApplyImportWith(proof, w.importPlan(), ImportOptions{})
			return err
		}),
		"ExportConfig": exportProbe(true, func(w *saveWorld, proof AdminProof, out string) error {
			_, err := w.svc.ExportConfig(proof, ExportSelection{All: true}, out)
			return err
		}),
		"ExportConfigText": exportProbe(false, func(w *saveWorld, proof AdminProof, _ string) error {
			_, _, err := w.svc.ExportConfigText(proof, ExportSelection{All: true}, nil)
			return err
		}),
		"ExportConfigWithSecrets": exportProbe(true, func(w *saveWorld, proof AdminProof, out string) error {
			_, err := w.svc.ExportConfigWithSecrets(proof, ExportSelection{Connections: []string{"docs"}}, out,
				SecretExport{ExportPassphrase: asking(secExportP)})
			return err
		}),
		"Rename": func(t *testing.T) proofProbe {
			w := newRenameWorld(t)
			plan, err := w.svc.PlanRename(RenameConnection, "vault-wiki", "renamed-wiki", true)
			if err != nil {
				t.Fatalf("PlanRename() = %v", err)
			}
			return proofProbe{dirs: []string{w.dir}, writes: true, call: func(proof AdminProof) error {
				_, err := w.svc.Rename(context.Background(), proof, plan)
				return err
			}}
		},
	})
}

// importPlan is a planned import that adds one connection.
func (w *saveWorld) importPlan() *ImportPlan {
	return &ImportPlan{before: w.cfg, cfg: w.withConnection(), base: w.rev,
		Entries: []ImportEntry{{Section: ImportConnections, Name: "second", Action: ImportActionCreate}}}
}

// exportProbe is the probe of an export; writes says whether it leaves a file.
func exportProbe(writes bool, call func(*saveWorld, AdminProof, string) error) func(*testing.T) proofProbe {
	return func(t *testing.T) proofProbe {
		w := newSaveWorld(t)
		dir := t.TempDir()
		return proofProbe{dirs: []string{dir}, writes: writes, call: func(proof AdminProof) error {
			return call(w, proof, filepath.Join(dir, "export.yaml"))
		}}
	}
}

func TestEveryManagingFunctionDemandsAnAdminProof(t *testing.T) {
	found := handleFuncs(t)
	listed := map[string]int{}
	for _, name := range slices.Concat(funcReads, funcSources, slices.Collect(maps.Keys(funcExceptions)),
		slices.Collect(maps.Keys(funcProbes))) {
		listed[name]++
		if _, ok := found[name]; !ok {
			t.Errorf("%s is listed, but there is no such exported function that reaches a handle", name)
		}
	}
	for name, takes := range found {
		switch _, probed := funcProbes[name]; {
		case listed[name] == 0:
			t.Errorf("%s is new here: let it take an AdminProof, check it with demandProof before anything is "+
				"written, and add a probe; a function that only reads goes to funcReads", name)
		case listed[name] > 1:
			t.Errorf("%s stands in more than one list", name)
		case takes && !probed:
			t.Errorf("%s takes a proof: remove it from its list and add a probe", name)
		}
	}
	for name, probe := range funcProbes {
		t.Run(name, func(t *testing.T) { probeProof(t, probe) })
	}
}

// handleFuncs returns the exported functions and methods of this package, Service's aside, that reach a
// handle, each with whether it takes an AdminProof.
func handleFuncs(t *testing.T) map[string]bool {
	t.Helper()
	decls, structs := packageDecls(t)
	handles := handleTypes(structs)
	out := map[string]bool{}
	for _, d := range decls {
		name, types, ok := exportedFunc(d)
		if ok && slices.ContainsFunc(types, func(e ast.Expr) bool { return reaches(handles, e) }) {
			out[name] = slices.ContainsFunc(types, isProof)
		}
	}
	return out
}

func isProof(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == "AdminProof"
}

// exportedFunc names an exported function, or method of an exported type other than Service, and lists the
// types of its receiver and parameters.
func exportedFunc(d *ast.FuncDecl) (name string, types []ast.Expr, ok bool) {
	name = d.Name.Name
	if d.Recv != nil {
		recv := d.Recv.List[0].Type
		if star, isStar := recv.(*ast.StarExpr); isStar {
			recv = star.X
		}
		id, isName := recv.(*ast.Ident)
		if !isName || !id.IsExported() || id.Name == "Service" {
			return "", nil, false
		}
		name, types = id.Name+"."+name, append(types, id)
	}
	for _, p := range d.Type.Params.List {
		types = append(types, p.Type)
	}
	return name, types, d.Name.IsExported()
}

// packageDecls parses the functions and struct types of this package.
func packageDecls(t *testing.T) ([]*ast.FuncDecl, map[string]*ast.StructType) {
	t.Helper()
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var decls []*ast.FuncDecl
	structs := map[string]*ast.StructType{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch d := n.(type) {
			case *ast.FuncDecl:
				decls = append(decls, d)
				return false
			case *ast.TypeSpec:
				if st, ok := d.Type.(*ast.StructType); ok {
					structs[d.Name.Name] = st
				}
			}
			return true
		})
	}
	return decls, structs
}

// handleTypes are the types that give access to the configuration, secrets or the vault; a struct that holds
// one is one itself.
func handleTypes(structs map[string]*ast.StructType) map[string]bool {
	handles := map[string]bool{"vault.Vault": true, "config.Store": true, "Secrets": true, "Service": true}
	for grown := true; grown; {
		grown = false
		for name, st := range structs {
			if !handles[name] && reaches(handles, st.Fields) {
				handles[name], grown = true, true
			}
		}
	}
	return handles
}

// reaches reports whether the type expression names a handle anywhere, function types aside.
func reaches(handles map[string]bool, expr ast.Node) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncType:
			return false
		case *ast.SelectorExpr:
			if pkg, ok := x.X.(*ast.Ident); ok {
				found = found || handles[pkg.Name+"."+x.Sel.Name]
			}
			return false
		case *ast.Ident:
			found = found || handles[x.Name]
		}
		return true
	})
	return found
}

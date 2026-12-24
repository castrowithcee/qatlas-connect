package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// guardedWrites are writes of packages that cannot demand an admin proof themselves. Only internal/manage,
// which demands it, calls them.
var guardedWrites = map[string][]string{
	"internal/approval":     {"Approve", "Revoke"},
	"internal/vaultmigrate": {"Write", "SwitchCredentials"},
}

// guardedMethods are the writes of the vault a surface could call on a handle of its own. Only internal/manage
// and the vault itself call them.
var guardedMethods = []string{"ChangePassphrase", "CreateToken", "RevokeToken", "SetUpdateBehaviour"}

// vaultHolders hand out a vault handle. Without type checking, a method counts as the vault's only in a package
// that imports one of them, so a method of the same name elsewhere is not met.
var vaultHolders = []string{"internal/vault", "internal/secret", "internal/manage"}

func TestArchitectureGuardedWrites(t *testing.T) {
	root := os.DirFS(moduleRoot(t))
	module, err := modulePath(root)
	if err != nil {
		t.Fatal(err)
	}
	files, holds := sourcesOutsideManage(t, root, module)
	for p, file := range files {
		uses := guardedUses(file, module)
		if holds[path.Dir(p)] && path.Dir(p) != "internal/vault" {
			uses = append(uses, guardedCalls(file)...)
		}
		for _, use := range uses {
			t.Errorf("%s uses %s: call the function of internal/manage that demands an admin proof", p, use)
		}
	}
}

// sourcesOutsideManage parses the production files outside internal/manage and says which directories can
// hold a vault handle.
func sourcesOutsideManage(t *testing.T, root fs.FS, module string) (files map[string]*ast.File, holds map[string]bool) {
	t.Helper()
	files, holds = map[string]*ast.File{}, map[string]bool{}
	err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && skipDir(d.Name()) || p == "internal/manage" {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src, err := fs.ReadFile(root, p)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), p, src, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		files[p] = file
		for _, spec := range file.Imports {
			target, _ := strconv.Unquote(spec.Path.Value)
			if slices.Contains(vaultHolders, strings.TrimPrefix(target, module+"/")) {
				holds[path.Dir(p)] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files, holds
}

// guardedCalls lists the guarded methods file names on a value; a function of an imported package is none.
func guardedCalls(file *ast.File) []string {
	packages := map[string]bool{}
	for _, spec := range file.Imports {
		target, _ := strconv.Unquote(spec.Path.Value)
		local := path.Base(target)
		if spec.Name != nil {
			local = spec.Name.Name
		}
		packages[local] = true
	}
	var uses []string
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains(guardedMethods, sel.Sel.Name) {
			if x, isName := sel.X.(*ast.Ident); !isName || !packages[x.Name] {
				uses = append(uses, "the method "+sel.Sel.Name)
			}
		}
		return true
	})
	return uses
}

func TestGuardedCallsTellMethodsFromFunctions(t *testing.T) {
	const src = `package x
import "example.test/internal/manage"
func f() { v.CreateToken(); m.secrets.Vault().RevokeToken(); manage.ChangePassphrase() }`
	file, err := parser.ParseFile(token.NewFileSet(), "x.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := guardedCalls(file), []string{"the method CreateToken", "the method RevokeToken"}; !slices.Equal(got, want) {
		t.Fatalf("guardedCalls() = %v, want %v", got, want)
	}
}

// guardedUses lists the guarded writes file names.
func guardedUses(file *ast.File, module string) []string {
	imported := map[string][]string{}
	for _, spec := range file.Imports {
		target, _ := strconv.Unquote(spec.Path.Value)
		rel := strings.TrimPrefix(target, module+"/")
		if names, ok := guardedWrites[rel]; ok {
			local := path.Base(rel)
			if spec.Name != nil {
				local = spec.Name.Name
			}
			imported[local] = names
		}
	}
	var uses []string
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && slices.Contains(imported[pkg.Name], sel.Sel.Name) {
				uses = append(uses, pkg.Name+"."+sel.Sel.Name)
			}
		}
		return true
	})
	return uses
}

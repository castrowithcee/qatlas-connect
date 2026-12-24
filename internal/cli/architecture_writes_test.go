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

func TestArchitectureGuardedWrites(t *testing.T) {
	root := os.DirFS(moduleRoot(t))
	module, err := modulePath(root)
	if err != nil {
		t.Fatal(err)
	}
	err = fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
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
		for _, use := range guardedUses(file, module) {
			t.Errorf("%s uses %s: call the function of internal/manage that demands an admin proof", p, use)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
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

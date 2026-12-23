package cli

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// isolationFindings returns every start of a goroutine and every import of the vault or the vault process in
// the code under internal/provider, tests aside. A goroutine starts with a go statement, or through a method
// or function named Go or AfterFunc, as in sync, errgroup, context and time.
func isolationFindings(fsys fs.FS) ([]archFinding, error) {
	module, err := modulePath(fsys)
	if err != nil {
		return nil, err
	}
	var findings []archFinding
	err = fs.WalkDir(fsys, strings.TrimSuffix(providerRoot, "/"), func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && skipDir(d.Name()):
			return fs.SkipDir
		case d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go"):
			return nil
		}
		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), p, src, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("parse %s: %w", p, err)
		}
		for _, imp := range file.Imports {
			target, _ := strconv.Unquote(imp.Path.Value)
			if rel := strings.TrimPrefix(target, module+"/"); rel == "internal/vault" || rel == "internal/vaultproc" {
				findings = append(findings, archFinding{ruleIsolation, p, rel})
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if item := goroutineStart(n); item != "" {
				findings = append(findings, archFinding{ruleIsolation, p, item})
			}
			return true
		})
		return nil
	})
	return dedupeFindings(findings), err
}

func goroutineStart(n ast.Node) string {
	switch n := n.(type) {
	case *ast.GoStmt:
		return "go statement"
	case *ast.SelectorExpr:
		if n.Sel.Name != "Go" && n.Sel.Name != "AfterFunc" {
			return ""
		}
		if x, ok := n.X.(*ast.Ident); ok {
			return x.Name + "." + n.Sel.Name
		}
		return n.Sel.Name
	}
	return ""
}

func TestArchitectureIsolationRule(t *testing.T) {
	const alpha = "internal/provider/alpha/"
	files := map[string]string{
		alpha + "go.go":                     "package alpha\n\nfunc f() { go f() }\n",
		alpha + "after.go":                  "package alpha\n\nimport \"context\"\n\nvar _ = context.AfterFunc\n",
		alpha + "leaf/group.go":             "package leaf\n\nimport \"sync\"\n\nfunc f() { var g sync.WaitGroup; g.Go(f) }\n",
		alpha + "vault.go":                  "package alpha\n\nimport _ \"example.com/m/internal/vault\"\n",
		"internal/provider/shared/proc.go":  "package shared\n\nimport _ \"example.com/m/internal/vaultproc\"\n",
		"internal/provider/base.go":         "package provider\n\nfunc f() { go f() }\n",
		"internal/provider/base_test.go":    "package provider\n\nfunc g() { go g() }\n",
		"internal/core/go.go":               "package core\n\nfunc f() { go f() }\n",
		alpha + "testdata/x.go":             "package x\n\nfunc f() { go f() }\n",
		"internal/provider/shared/clean.go": "package shared\n\nimport _ \"example.com/m/internal/secret\"\n",
	}
	got, err := isolationFindings(archFS(files))
	if err != nil {
		t.Fatal(err)
	}
	want := []archFinding{
		{ruleIsolation, alpha + "after.go", "context.AfterFunc"},
		{ruleIsolation, alpha + "go.go", "go statement"},
		{ruleIsolation, alpha + "leaf/group.go", "g.Go"},
		{ruleIsolation, alpha + "vault.go", "internal/vault"},
		{ruleIsolation, "internal/provider/base.go", "go statement"},
		{ruleIsolation, "internal/provider/shared/proc.go", "internal/vaultproc"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("findings = %v, want %v", got, want)
	}
	if problems := architectureProblems(got[:1], nil); len(problems) != 1 || !strings.Contains(problems[0], "rule 6") {
		t.Errorf("problems = %q, want one naming the rule", problems)
	}
	if _, err := fs.Stat(os.DirFS(moduleRoot(t)), strings.TrimSuffix(providerRoot, "/")); err != nil {
		t.Errorf("the rule looks at no package: %v", err)
	}
}

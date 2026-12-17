package provider_test

// Seam guard: a package-level http.RoundTripper in provider code is a test seam. Production code leaves it
// nil, so every provider request goes through the transport that applies trust (see provider.NoRedirectClient);
// only test files set one. A seam set outside tests would bypass that trust unnoticed.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
)

func TestTransportSeamsStayUnsetOutsideTests(t *testing.T) {
	problems, err := transportSeamProblems(os.DirFS(providerTree(t)))
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}

func TestTransportSeamGuardFindsASetSeam(t *testing.T) {
	fsys := fstest.MapFS{
		"alpha/seam.go": {Data: []byte("package alpha\nimport \"net/http\"\nvar transport http.RoundTripper\n" +
			"func use() { transport = http.NewFileTransport(nil) }\n")},
		"alpha/seam_test.go": {Data: []byte("package alpha\nfunc set() { transport = nil }\n")},
		"beta/seam.go": {Data: []byte("package beta\nimport \"net/http\"\n" +
			"var transport http.RoundTripper = http.NewFileTransport(nil)\n")},
		"gamma/seam.go": {Data: []byte("package gamma\nimport \"net/http\"\nvar transport http.RoundTripper\n" +
			"func use() { transport := 1; _ = transport }\n")},
	}
	got, err := transportSeamProblems(fsys)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"alpha/seam.go: sets the transport seam transport outside a test",
		"beta/seam.go: sets the transport seam transport outside a test"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("problems = %q, want %q", got, want)
	}
}

// transportSeamProblems reports every non-test file that initialises or assigns a package-level
// http.RoundTripper of its package.
func transportSeamProblems(fsys fs.FS) ([]string, error) {
	files, err := nonTestFiles(fsys)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, pkg := range files {
		seams := map[string]bool{}
		for name, file := range pkg {
			for _, spec := range seamSpecs(file) {
				for _, ident := range spec.Names {
					seams[ident.Name] = true
				}
				if len(spec.Values) > 0 {
					problems = append(problems, name+": sets the transport seam "+spec.Names[0].Name+" outside a test")
				}
			}
		}
		for name, file := range pkg {
			problems = append(problems, seamAssignments(name, file, seams)...)
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// nonTestFiles parses every non-test Go file below the root of fsys, by directory and path.
func nonTestFiles(fsys fs.FS) (map[string]map[string]*ast.File, error) {
	files := map[string]map[string]*ast.File{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && p == "googleads/gen":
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
		if files[path.Dir(p)] == nil {
			files[path.Dir(p)] = map[string]*ast.File{}
		}
		files[path.Dir(p)][p] = file
		return nil
	})
	return files, err
}

// seamSpecs returns the package-level variable declarations of type http.RoundTripper in file.
func seamSpecs(file *ast.File) []*ast.ValueSpec {
	var specs []*ast.ValueSpec
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			if vs, ok := spec.(*ast.ValueSpec); ok && isSelector(vs.Type, "http", "RoundTripper") {
				specs = append(specs, vs)
			}
		}
	}
	return specs
}

// seamAssignments reports every assignment in file to one of seams; a declaration with := makes a new
// variable and is no assignment.
func seamAssignments(name string, file *ast.File, seams map[string]bool) []string {
	var problems []string
	ast.Inspect(file, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || assign.Tok == token.DEFINE {
			return true
		}
		for _, lhs := range assign.Lhs {
			if ident, ok := lhs.(*ast.Ident); ok && seams[ident.Name] {
				problems = append(problems, name+": sets the transport seam "+ident.Name+" outside a test")
			}
		}
		return true
	})
	return problems
}

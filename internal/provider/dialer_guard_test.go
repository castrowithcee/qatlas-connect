package provider_test

// Dialer guard: the exported dialer fields of imapsmtp.Service are test seams. Production code leaves them nil,
// so every mail connection goes through the dialers there, which apply trust and verify the certificate.

import (
	"go/ast"
	"io/fs"
	"os"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
)

func TestDialerSeamsStayUnsetOutsideTests(t *testing.T) {
	problems, err := dialerSeamProblems(os.DirFS(providerTree(t)))
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}

func TestDialerSeamGuardFindsASetSeam(t *testing.T) {
	fsys := fstest.MapFS{
		"alpha/a.go":      {Data: []byte("package alpha\nvar s = imapsmtp.Service{DialIMAP: nil}\n")},
		"alpha/a_test.go": {Data: []byte("package alpha\nfunc f() { s.DialIMAP = nil }\n")},
		"beta/b.go":       {Data: []byte("package beta\nfunc f() { s.DialSMTP = nil }\n")},
		"imapsmtp/i.go": {Data: []byte("package imapsmtp\ntype Service struct{ DialIMAP func() }\n" +
			"func (s *Service) dialIMAP() { if s.DialIMAP != nil { s.DialIMAP() } }\n")},
		"imapsmtp/j.go": {Data: []byte("package imapsmtp\nfunc (s *Service) f() { s.DialIMAP = nil }\n")},
	}
	got, err := dialerSeamProblems(fsys)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"alpha/a.go: sets the dialer seam DialIMAP outside a test",
		"beta/b.go: sets the dialer seam DialSMTP outside a test",
		"imapsmtp/j.go: sets the dialer seam DialIMAP outside a test"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("problems = %q, want %q", got, want)
	}
}

// dialerSeamProblems reports every non-test file that assigns a dialer seam or sets it in a literal.
func dialerSeamProblems(fsys fs.FS) ([]string, error) {
	files, err := nonTestFiles(fsys)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, pkg := range files {
		for name, file := range pkg {
			ast.Inspect(file, func(n ast.Node) bool {
				for _, seam := range setDialers(n) {
					problems = append(problems, name+": sets the dialer seam "+seam+" outside a test")
				}
				return true
			})
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// setDialers returns the dialer seams that n itself sets.
func setDialers(n ast.Node) []string {
	var targets []ast.Expr
	switch n := n.(type) {
	case *ast.AssignStmt:
		targets = n.Lhs
	case *ast.KeyValueExpr:
		targets = []ast.Expr{n.Key}
	}
	var seams []string
	for _, target := range targets {
		if sel, ok := target.(*ast.SelectorExpr); ok {
			target = sel.Sel
		}
		if id, ok := target.(*ast.Ident); ok && (id.Name == "DialIMAP" || id.Name == "DialSMTP") {
			seams = append(seams, id.Name)
		}
	}
	return seams
}

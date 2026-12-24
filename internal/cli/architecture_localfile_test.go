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
	"testing/fstest"
)

// Identifiers a provider must not use: they open a file in the running process or name the concrete file
// types, while the call decides who opens a local file.
var providerForbiddenFileUse = map[string][]string{
	"internal/localfile": {"Upload", "Download", "OpenForUpload", "OpenRangeForUpload", "CreateForDownload",
		"InProcess", "WithOpener"},
	"os": {"Open", "OpenFile", "OpenRoot", "OpenInRoot", "Root", "Create", "CreateTemp", "NewFile", "DirFS",
		"CopyFS", "ReadFile", "WriteFile"},
	"io/ioutil": {"ReadFile", "WriteFile", "TempFile"},
}

// Files that open files of their own, none of them a local file of a call, with the reason. A key that ends
// in a slash covers a directory.
var providerFileExceptions = map[string]string{
	"internal/provider/osroots_linux.go": "reads the certificate authorities of the system",
	"internal/provider/aws/gen/":         "code generator run by a developer",
	"internal/provider/googleads/gen/":   "code generator run by a developer",
}

// providerFileFindings returns "file: use" for every forbidden use in the provider sources of fsys, and the
// exceptions that covered one.
func providerFileFindings(fsys fs.FS, module string) (findings []string, used map[string]bool, err error) {
	used = map[string]bool{}
	err = fs.WalkDir(fsys, strings.TrimSuffix(providerRoot, "/"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), p, src, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		uses := forbiddenFileUses(file, module)
		for key := range providerFileExceptions {
			if len(uses) > 0 && (p == key || strings.HasSuffix(key, "/") && strings.HasPrefix(p, key)) {
				used[key], uses = true, nil
			}
		}
		for _, use := range uses {
			findings = append(findings, p+": "+use)
		}
		return nil
	})
	return findings, used, err
}

// forbiddenFileUses resolves import aliases; a dot import of a restricted package counts as a use.
func forbiddenFileUses(file *ast.File, module string) []string {
	var uses []string
	byLocal := map[string]string{}
	for _, imp := range file.Imports {
		target, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		rel := strings.TrimPrefix(target, module+"/")
		if providerForbiddenFileUse[rel] == nil {
			continue
		}
		local := path.Base(rel)
		if imp.Name != nil {
			local = imp.Name.Name
		}
		if local == "." {
			uses = append(uses, "dot import of "+rel)
		}
		byLocal[local] = rel
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && slices.Contains(providerForbiddenFileUse[byLocal[id.Name]], sel.Sel.Name) {
				uses = append(uses, path.Base(byLocal[id.Name])+"."+sel.Sel.Name)
			}
		}
		return true
	})
	return uses
}

func TestArchitectureProviderFiles(t *testing.T) {
	fsys := os.DirFS(moduleRoot(t))
	module, err := modulePath(fsys)
	if err != nil {
		t.Fatal(err)
	}
	findings, used, err := providerFileFindings(fsys, module)
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range findings {
		t.Errorf("%s: a provider takes local files from the call, through localfile.OpenUpload, "+
			"OpenUploadRange or CreateDownload", finding)
	}
	for key, reason := range providerFileExceptions {
		if reason == "" || !used[key] {
			t.Errorf("exception %q has no reason or is stale", key)
		}
	}
}

func TestArchitectureProviderFilesDetectsViolations(t *testing.T) {
	for name, src := range map[string]string{
		"localfile.OpenForUpload": `import "example.com/m/internal/localfile"; var _ = localfile.OpenForUpload`,
		"localfile.Download":      `import lf "example.com/m/internal/localfile"; var _ *lf.Download`,
		"os.Open":                 `import "os"; var _ = os.Open`,
		"dot import of os":        `import . "os"`,
	} {
		findings, _, err := providerFileFindings(fstest.MapFS{
			"internal/provider/alpha/alpha.go": {Data: []byte("package alpha; " + src)},
		}, "example.com/m")
		want := "internal/provider/alpha/alpha.go: " + name
		if err != nil || !slices.Equal(findings, []string{want}) {
			t.Errorf("%s: findings = %v, err = %v, want %q", name, findings, err, want)
		}
	}
}

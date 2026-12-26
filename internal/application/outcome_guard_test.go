package application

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

// Outcome guard: a new exported error type or sentinel in a package whose errors can leave Invoke fails the
// test until an outcome carries it or an exception says why it never leaves Invoke. The packages follow from
// the imports of the core and of every provider, so no list of them can go stale. The guard reads source, so
// it covers the files of every platform.

const (
	guardModule   = "github.com/castrowithcee/qatlas-connect/"
	guardCore     = "internal/application"
	guardProvider = "internal/provider"
)

// notCarried are the exported errors that never leave Invoke with something to recognize, by reason.
var notCarried = map[string][]string{
	"raised only while the configuration is edited or loaded": {
		"internal/config.ConflictError", "internal/config.ErrConflict", "internal/config.InUseError",
		"internal/config.NotThereError", "internal/config.TakenError",
		"internal/config.ErrExpiryFormat", "internal/config.ErrExpiryPast",
	},
	"Invoke refuses a faulty connection with capability.UnsupportedError": {
		"internal/config.FaultyConnectionError", "internal/config.Problem",
	},
	"raised only while the registry is built": {
		"internal/capability.DuplicateError", "internal/capability.VersionConflictError",
	},
	"raised only by the connection test of a provider": {
		"internal/provider.TestFailure",
	},
	"raised only while a person browses targets": {
		"internal/config.ErrTargetBrowseUnsupported",
	},
	"raised only while a credential is deleted": {
		"internal/secret.RemainingError",
	},
	"reaches the caller as a warning in the audit lines": {
		"internal/invokelog.UnsignedError",
		"github.com/castrowithcee/qatlas-kit/auditlog.RetentionError",
	},
	"Invoke turns it into PanicError": {
		"internal/provider.ErrPanicked",
	},
	"RequestTools turns it into InvalidRequestError": {
		"internal/accessrequest.InvalidError",
	},
	"raised only while a person decides a tool request": {
		"internal/accessrequest.ErrConnectionMissing", "internal/accessrequest.ErrNotOpen",
		"internal/accessrequest.ErrProviderMismatch",
	},
	"raised only while a person manages the vault": {
		"internal/vault.ErrAlreadyEncrypted", "internal/vault.ErrApprovalTaken",
		"internal/vault.ErrEmptyExportPassphrase", "internal/vault.ErrEmptyReplacement",
		"internal/vault.ErrEntryTaken", "internal/vault.ErrExists", "internal/vault.ErrExportTooLarge",
		"internal/vault.ErrKeepUnlockedNeedsPassphrase", "internal/vault.ErrMachineKeyNotRenewed", "internal/vault.ErrNoModels",
		"internal/vault.ErrNoRecoveryKey", "internal/vault.ErrNothingToStartOver",
		"internal/vault.ErrTokenExists", "internal/vault.ErrTokenExpired", "internal/vault.ErrTokenNotFound",
		"internal/vault.ErrTokensTampered", "internal/vault.ErrTokenUnknown", "internal/vault.ErrVaultReplaced",
		"internal/vault.ErrWrongExportPassphrase", "internal/vault.ErrWrongRecoveryKey",
	},
}

// knownToSurfaces are the types a surface recognizes that errorTypes does not list by this name, by reason.
var knownToSurfaces = map[string]string{
	"github.com/castrowithcee/qatlas-kit/cli.Failure":   "the surface builds it",
	"github.com/castrowithcee/qatlas-kit/cobracli.Exit": "the surface builds it",
	"internal/application.InvalidRequestError":          "alias of a type of internal/provider",
	"internal/application.RequestBlockedError":          "alias of a type of internal/accessrequest",
	"internal/vault.PermissionError":                    "alias of a type of the kit",
}

// carriedNames are the errors an outcome carries, as import path and name, module-relative for own packages.
func carriedNames() map[string]bool {
	names := map[string]bool{}
	for _, typ := range errorTypes {
		names[strings.TrimPrefix(typ.PkgPath(), guardModule)+"."+typ.Name()] = true
	}
	for _, s := range sentinels {
		names["internal/"+s.name] = true
	}
	return names
}

func TestEveryErrorOfInvokeIsCarried(t *testing.T) {
	root := os.DirFS("../..")
	found, err := exportedErrors(root)
	if err != nil {
		t.Fatal(err)
	}
	known := carriedNames()
	for reason, names := range notCarried {
		for _, name := range names {
			if known[name] || !slices.Contains(found, name) {
				t.Errorf("the exception %s (%s) is not needed any more; remove it", name, reason)
			}
			known[name] = true
		}
	}
	for _, name := range missingFrom(found, known) {
		t.Errorf("%s has no transferable form: add it to errorTypes or sentinels, or to notCarried with the reason "+
			"why it never leaves Invoke", name)
	}
}

// What a surface recognizes in an error of Invoke must be carried, types of other modules included.
func TestEveryErrorTheSurfacesRecognizeIsCarried(t *testing.T) {
	known := carriedNames()
	for name := range knownToSurfaces {
		known[name] = true
	}
	files, err := fs.Glob(os.DirFS("../cli"), "*.go")
	if err != nil {
		t.Fatal(err)
	}
	var recognized []string
	for _, name := range files {
		if name == "operations.go" || strings.HasPrefix(name, "errors") || strings.HasPrefix(name, "mcp") {
			if !strings.HasSuffix(name, "_test.go") {
				file, err := parser.ParseFile(token.NewFileSet(), "../cli/"+name, nil, parser.SkipObjectResolution)
				if err != nil {
					t.Fatal(err)
				}
				recognized = append(recognized, asTargets(file)...)
			}
		}
	}
	if !slices.Contains(recognized, "internal/provider.Error") || len(recognized) < 15 {
		t.Fatalf("found only %v; adjust the files this test reads", recognized)
	}
	for _, name := range missingFrom(recognized, known) {
		t.Errorf("a surface recognizes %s, which has no transferable form: add it to errorTypes", name)
	}
}

func TestOutcomeGuardFindsNewErrors(t *testing.T) {
	source := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	found, err := exportedErrors(fstest.MapFS{
		"internal/application/a.go": source(`package application
import "github.com/castrowithcee/qatlas-connect/internal/fresh"
var ErrFresh = fresh.New()
var ErrorCount int
type NewError struct{}
func (e *NewError) Error() string { return "" }
type hiddenError struct{}
func (e *hiddenError) Error() string { return "" }
type Shown = hiddenError
type Same = fresh.Refusal`),
		"internal/application/a_test.go": source(`package application
type TestError struct{ error }`),
		"internal/fresh/a.go": source(`package fresh
import kit "example.com/kit/store"
type Refusal string
type KitError = kit.OpenError
type Options = kit.Options
type Embedded struct{ error }
type Extended struct{ *Refusal }
type Plain struct{ err error }
var ( errInner, ErrOuter = 1, 2 )`),
		"internal/fresh/b_windows.go": source(`package fresh
func (r Refusal) Error() string { return "" }
func (p Plain) Error(code int) string { return "" }`),
		"internal/provider/own/a.go": source(`package own
type OwnError struct{ error }
var ErrOwn = 1`),
		"internal/elsewhere/a.go": source(`package elsewhere
type FarError struct{ error }`),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"example.com/kit/store.OpenError", "internal/application.ErrFresh", "internal/application.NewError",
		"internal/application.hiddenError", "internal/fresh.Embedded", "internal/fresh.ErrOuter",
		"internal/fresh.Extended", "internal/fresh.Refusal", "internal/provider/own.OwnError",
	}
	if !slices.Equal(found, want) {
		t.Errorf("found %v, want %v", found, want)
	}
	if missing := missingFrom(found, carriedNames()); !slices.Equal(missing, want) {
		t.Errorf("only %v would fail the guard, want %v", missing, want)
	}
}

func missingFrom(found []string, known map[string]bool) []string {
	var missing []string
	for _, name := range found {
		if !known[name] {
			missing = append(missing, name)
		}
	}
	return missing
}

// exportedErrors returns the exported error types and sentinels of the core, of every provider, and of all
// packages of the module these import, sorted.
func exportedErrors(root fs.FS) ([]string, error) {
	queue := []string{guardCore}
	err := fs.WalkDir(root, guardProvider, func(name string, entry fs.DirEntry, err error) error {
		if err == nil && entry.IsDir() {
			if entry.Name() == "testdata" {
				return fs.SkipDir
			}
			queue = append(queue, name)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	var found []string
	seen := map[string]bool{}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		if seen[dir] {
			continue
		}
		seen[dir] = true
		files, err := parsePackage(root, dir)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			for _, imported := range importsOf(file) {
				if own, ok := strings.CutPrefix(imported, guardModule); ok {
					queue = append(queue, own)
				}
			}
		}
		found = append(found, packageErrors(dir, files)...)
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

func parsePackage(root fs.FS, dir string) ([]*ast.File, error) {
	names, err := fs.Glob(root, dir+"/*.go")
	if err != nil {
		return nil, err
	}
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := fs.ReadFile(root, name)
		if err != nil {
			return nil, err
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, nil
}

// importsOf maps the name each import of file is used by to its path.
func importsOf(file *ast.File) map[string]string {
	imports := map[string]string{}
	for _, spec := range file.Imports {
		target, _ := strconv.Unquote(spec.Path.Value)
		name := path.Base(target)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = target
	}
	return imports
}

// packageErrors returns the exported errors that the files of the package dir declare. The sentinels of a
// single provider are left out: neither the core nor a surface may name a provider, so none asks for them.
func packageErrors(dir string, files []*ast.File) []string {
	methods := errorMethods(files)
	var found []string
	for _, file := range files {
		imports := importsOf(file)
		for _, decl := range file.Decls {
			decl, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					if name := errorTypeName(dir, spec, methods, imports); name != "" {
						found = append(found, name)
					}
				case *ast.ValueSpec:
					if decl.Tok != token.VAR || strings.HasPrefix(dir, guardProvider+"/") {
						continue
					}
					for _, name := range spec.Names {
						if rest, ok := strings.CutPrefix(name.Name, "Err"); ok && token.IsExported(rest) {
							found = append(found, dir+"."+name.Name)
						}
					}
				}
			}
		}
	}
	return found
}

// errorMethods returns the names of the types with a method Error() string.
func errorMethods(files []*ast.File) map[string]bool {
	methods := map[string]bool{"error": true}
	for _, file := range files {
		for _, decl := range file.Decls {
			method, ok := decl.(*ast.FuncDecl)
			if ok && method.Recv != nil && method.Name.Name == "Error" && method.Type.Params.NumFields() == 0 {
				methods[typeName(method.Recv.List[0].Type)] = true
			}
		}
	}
	return methods
}

// typeName is the name of a type of the same package or of a pointer to it, or "" for any other type.
func typeName(expr ast.Expr) string {
	if pointer, ok := expr.(*ast.StarExpr); ok {
		expr = pointer.X
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}

// errorTypeName returns the qualified name of the error type spec exports, or "". An alias counts as the
// type it stands for. One of another module is an error where its name says so, since its source is not read;
// one of this module is found in its own package.
func errorTypeName(dir string, spec *ast.TypeSpec, methods map[string]bool, imports map[string]string) string {
	if !spec.Name.IsExported() {
		return ""
	}
	if spec.Assign.IsValid() {
		if target, ok := spec.Type.(*ast.SelectorExpr); ok {
			name := imports[typeName(target.X)] + "." + target.Sel.Name
			if strings.HasSuffix(name, "Error") && !strings.HasPrefix(name, guardModule) {
				return name
			}
			return ""
		}
		if name := typeName(spec.Type); methods[name] {
			return dir + "." + name
		}
		return ""
	}
	isError := methods[spec.Name.Name]
	if fields, ok := spec.Type.(*ast.StructType); ok {
		for _, field := range fields.Fields.List {
			isError = isError || len(field.Names) == 0 && methods[typeName(field.Type)]
		}
	}
	if !isError {
		return ""
	}
	return dir + "." + spec.Name.Name
}

// asTargets returns the types of other packages that file passes to errors.As as pointers.
func asTargets(file *ast.File) []string {
	imports := importsOf(file)
	var found []string
	for _, decl := range file.Decls {
		declared, used := map[string]string{}, map[string]bool{}
		ast.Inspect(decl, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.ValueSpec:
				if pointer, ok := node.Type.(*ast.StarExpr); ok {
					if target, ok := pointer.X.(*ast.SelectorExpr); ok {
						for _, name := range node.Names {
							declared[name.Name] = strings.TrimPrefix(imports[typeName(target.X)], guardModule) + "." + target.Sel.Name
						}
					}
				}
			case *ast.CallExpr:
				if called, ok := node.Fun.(*ast.SelectorExpr); ok && called.Sel.Name == "As" && len(node.Args) == 2 {
					if target, ok := node.Args[1].(*ast.UnaryExpr); ok {
						used[typeName(target.X)] = true
					}
				}
			}
			return true
		})
		for name, target := range declared {
			if used[name] {
				found = append(found, target)
			}
		}
	}
	return found
}

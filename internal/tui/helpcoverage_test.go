package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/tuidocs"
	"github.com/castrowithcee/qatlas-kit/helppages"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// helpPlaceholder reports whether a page may name {name}: every action of the key table.
func helpPlaceholder(name string) bool {
	return slices.ContainsFunc(keymap.Actions(), func(a kittui.Action) bool { return string(a.ID) == name })
}

// Every screen ID has a page in both languages, or stands in helpMissing with its reason. The list only
// shrinks: a page for an entry on it, or an entry for no screen, fails the test.
func TestHelpPagesCoverTheScreens(t *testing.T) {
	err := helppages.CheckCoverage(helppages.Coverage{
		Pages: tuidocs.FS, Screens: allHelpScreens(), Languages: []i18n.Lang{i18n.English, i18n.German},
		Placeholder: helpPlaceholder, Missing: helpMissing(),
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A new screen, section, step or question needs an ID: the tables the IDs come from hold an entry for every one.
func TestEveryScreenSectionAndStepHasAnID(t *testing.T) {
	for s := screen(0); s < screenCount; s++ {
		if screenHelps[s] == "" {
			t.Errorf("screen %d has no entry in screenHelps", s)
		}
	}
	seen := map[section]int{}
	for a := area(0); a < areaCount; a++ {
		for _, s := range areaSections[a] {
			seen[s]++
		}
	}
	for s := section(0); s < sectionCount; s++ {
		if seen[s] != 1 {
			t.Errorf("section %d is in %d areas, want 1", s, seen[s])
		}
		if tabHelp(s) == "" {
			t.Errorf("section %d has no tab ID", s)
		}
	}
	for what, names := range map[string][]string{"setup": setupStepNames, "export": exportStepNames[:], "import": importStepNames[:]} {
		for i, name := range names {
			if name == "" {
				t.Errorf("%s step %d has no name", what, i)
			}
		}
	}
	ids := allHelpScreens()
	if slices.ContainsFunc(ids, func(id string) bool { return id == "" || strings.HasPrefix(id, "·") }) {
		t.Errorf("an ID is empty or a marker: %q", ids)
	}
}

// Every title of a question in the sources is in dialogTitles, so its dialog has an ID.
func TestEveryQuestionTitleHasAnID(t *testing.T) {
	consts, titles := askTitleSources(t)
	if len(titles) < 20 {
		t.Fatalf("found only %d question titles; the scan does not read the sources", len(titles))
	}
	for name, where := range titles {
		if _, isConst := consts[name]; !isConst {
			// A title held in a variable, such as that of a path dialog, is listed by hand.
			continue
		}
		if !slices.Contains(dialogTitles, textID(consts[name])) {
			t.Errorf("%s: the question title %s is not in dialogTitles", where, name)
		}
	}
}

// askTitleSources reads the sources of the package: the string constants by name, and the constants that are the
// title of an ask literal with the place they stand at.
func askTitleSources(t *testing.T) (consts, titles map[string]string) {
	t.Helper()
	consts, titles = map[string]string{}, map[string]string{}
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.ValueSpec:
					addStringConsts(consts, n)
				case *ast.CompositeLit:
					addAskTitle(fset, titles, n)
				case *ast.AssignStmt:
					addAssignedTitle(fset, titles, n)
				}
				return true
			})
		}
	}
	return consts, titles
}

func addStringConsts(consts map[string]string, spec *ast.ValueSpec) {
	for i, name := range spec.Names {
		if i >= len(spec.Values) {
			return
		}
		if lit, ok := spec.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			consts[name.Name], _ = strconv.Unquote(lit.Value)
		}
	}
}

func addAskTitle(fset *token.FileSet, titles map[string]string, lit *ast.CompositeLit) {
	if id, ok := lit.Type.(*ast.Ident); !ok || id.Name != "ask" {
		return
	}
	for _, e := range lit.Elts {
		kv, _ := e.(*ast.KeyValueExpr)
		if kv == nil {
			continue
		}
		key, _ := kv.Key.(*ast.Ident)
		title, ok := kv.Value.(*ast.Ident)
		if key != nil && key.Name == "title" && ok && strings.HasPrefix(title.Name, "t") {
			titles[title.Name] = fset.Position(title.Pos()).String()
		}
	}
}

// addAssignedTitle takes a constant assigned to a field title, as a question does that changes its title.
func addAssignedTitle(fset *token.FileSet, titles map[string]string, assign *ast.AssignStmt) {
	for i, lhs := range assign.Lhs {
		sel, ok := lhs.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "title" || i >= len(assign.Rhs) {
			continue
		}
		if id, ok := assign.Rhs[i].(*ast.Ident); ok && strings.HasPrefix(id.Name, "t") {
			titles[id.Name] = fset.Position(id.Pos()).String()
		}
	}
}

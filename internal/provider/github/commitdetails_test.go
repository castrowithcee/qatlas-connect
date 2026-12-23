package github

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	authorJSON    = `{"name":"Ada Author","email":"ada@example.com","date":"2026-01-02T03:04:05+01:00"}`
	committerJSON = `{"name":"Cy Committer","email":"cy@example.com"}`
)

var (
	wantAuthor = map[string]any{"name": "Ada Author", "email": "ada@example.com",
		"date": "2026-01-02T03:04:05+01:00"}
	wantCommitter = map[string]any{"name": "Cy Committer", "email": "cy@example.com"}
)

// testSignature is put together at run time, so no signature block is stored in the repository.
func testSignature() string {
	return "-----BEGIN PGP " + "SIGNATURE-----\n\nsynthetic\n-----END PGP " + "SIGNATURE-----\n"
}

func pushBodies(t *testing.T, arguments string) (tree, commit map[string]any) {
	t.Helper()
	f, w, base := serveContentsWrite(t)
	head := strings.Repeat("a", 40)
	w.refs["main"], w.commitTrees[head] = head, strings.Repeat("b", 40)
	red := &redact.Redactor{}
	core := application.New(registry(t), contentsWriteConfig(base), resolver(red, nil), red)
	if _, err := invoke(t, core, filesPush.ID, "repo-listed", arguments, true); err != nil {
		t.Fatalf("files.push = %v", err)
	}
	for _, request := range f.recorded() {
		switch request.path {
		case actionsPrefix + "git/trees":
			tree = request.body
		case actionsPrefix + "git/commits":
			commit = request.body
		}
	}
	return tree, commit
}

func treeModes(tree map[string]any) []string {
	var modes []string
	for _, raw := range tree["tree"].([]any) {
		modes = append(modes, raw.(map[string]any)["mode"].(string))
	}
	return modes
}

func TestFilesPushWithoutCommitDetailsSendsTheSameRequest(t *testing.T) {
	tree, commit := pushBodies(t, `{"branch":"main","message":"m","files":[{"path":"a.sh","content":"x"}]}`)
	if got := treeModes(tree); !reflect.DeepEqual(got, []string{"100644"}) {
		t.Errorf("modes = %v", got)
	}
	want := map[string]any{"message": "m", "tree": commit["tree"], "parents": []any{strings.Repeat("a", 40)}}
	if !reflect.DeepEqual(commit, want) {
		t.Errorf("commit body = %v, want %v", commit, want)
	}
}

func TestFilesPushSendsAuthorCommitterSignatureAndModes(t *testing.T) {
	signature := testSignature()
	committer := `{"name":"Cy Committer","email":"cy@example.com","date":"2026-01-02T03:04:05Z"}`
	arguments := `{"branch":"main","message":"m","author":` + authorJSON + `,"committer":` + committer +
		`,"signature":"` + strings.ReplaceAll(signature, "\n", `\n`) + `","files":[` +
		`{"path":"a.sh","content":"x","mode":"100755"},{"path":"link","content":"a.sh","mode":"120000"},` +
		`{"path":"b","content":"x","mode":"100644"}]}`
	tree, commit := pushBodies(t, arguments)
	if got := treeModes(tree); !reflect.DeepEqual(got, []string{"100755", "120000", "100644"}) {
		t.Errorf("modes = %v", got)
	}
	if !reflect.DeepEqual(commit["author"], wantAuthor) || commit["signature"] != signature ||
		commit["committer"].(map[string]any)["date"] != "2026-01-02T03:04:05Z" {
		t.Errorf("commit body = %v", commit)
	}
}

func TestWorkflowFileCreateSendsAuthorAndCommitterOnlyWhenGiven(t *testing.T) {
	for _, extra := range []string{"", `,"author":` + authorJSON + `,"committer":` + committerJSON} {
		f, _, base := serveMaintain(t)
		red := &redact.Redactor{}
		core := application.New(registry(t), maintainConfig(base), resolver(red, nil), red)
		arguments := `{"path":".github/workflows/lint.yml","content":"on: push\n","message":"add"` + extra + `}`
		if _, err := invoke(t, core, workflowFilesCreate.ID, "maintainer", arguments, true); err != nil {
			t.Fatalf("workflow-files.create = %v", err)
		}
		requests := f.recorded()
		body := requests[len(requests)-1].body
		want := map[string]any{"message": "add", "content": "b246IHB1c2gK"}
		if extra != "" {
			want["author"], want["committer"] = wantAuthor, wantCommitter
		}
		if len(requests) != 1 || !reflect.DeepEqual(body, want) {
			t.Errorf("requests = %+v, want one with body %v", requests, want)
		}
	}
}

func TestCommitDetailsAreRefusedBeforeIOWithoutQuotingThem(t *testing.T) {
	f := &fakeGitHub{}
	reads := 0
	red := &redact.Redactor{}
	base := serve(t, f)
	push := application.New(registry(t), contentsWriteConfig(base), resolver(red, &reads), red)
	workflow := application.New(registry(t), maintainConfig(base), resolver(red, &reads), red)

	signed := `"signature":"` + strings.ReplaceAll(testSignature(), "\n", `\n`) + `"`
	people := []string{
		`"author":{"name":"Secretname"}`,
		`"author":{"name":"Secretname\nx","email":"hidden@example.com"}`,
		`"committer":{"name":"Secretname","email":"<hidden@example.com>"}`,
		`"author":{"name":"  ","email":"hidden@example.com"}`,
		`"author":{"name":"Secretname","email":"hidden@example.com","date":"yesterday"}`,
	}
	pushOnly := []string{
		signed,
		signed + `,"author":` + committerJSON,
		signed + `,"author":` + authorJSON + `,"committer":` + committerJSON,
		`"signature":"not armored","author":` + authorJSON,
		`"signature":"` + strings.Repeat("a", maxSignatureBytes+1) + `"`,
	}
	files := []string{
		`{"path":"a","content":"x","mode":"040000"}`,
		`{"path":"a","content":"x","mode":"160000"}`,
		`{"path":".github","content":"x","mode":"120000"}`,
		`{"path":".GitHub/Workflows","content":"x","mode":"120000"}`,
		`{"path":".github/workflows/a.yml","content":"x","mode":"120000"}`,
	}
	check := func(name string, core *application.Core, tool, connection, arguments string) {
		_, err := invoke(t, core, tool, connection, arguments, true)
		if !isInvalidRequest(err) {
			t.Errorf("%s(%s) = %v, want an invalid request", name, arguments, err)
		} else if strings.Contains(err.Error(), "Secretname") || strings.Contains(err.Error(), "hidden@") {
			t.Errorf("%s quotes a given name or address: %v", name, err)
		}
	}
	const pushStart = `{"branch":"main","message":"m",`
	const file = `"files":[{"path":"a","content":"x"}]`
	for _, extra := range append(people, pushOnly...) {
		check("push", push, filesPush.ID, "repo-listed", pushStart+file+","+extra+"}")
	}
	for _, entry := range files {
		check("push", push, filesPush.ID, "repo-listed", pushStart+`"files":[`+entry+`]}`)
	}
	const create = `{"path":".github/workflows/a.yml","content":"x","message":"m",`
	for _, extra := range append(people, signed) {
		check("create", workflow, workflowFilesCreate.ID, "maintainer", create+extra+"}")
	}
	if reads != 0 || len(f.recorded()) != 0 {
		t.Errorf("a refused call reached the credential or GitHub: %d reads, %v", reads, f.recorded())
	}
}

// GitHub's own account of a refusal is dropped when it repeats a given name or address.
func TestRefusalRepeatingAGivenAddressIsDropped(t *testing.T) {
	f, _, base := serveMaintain(t)
	f.failure = func(w http.ResponseWriter, _ *http.Request) bool {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"bad address ADA@example.com"}`))
		return true
	}
	red := &redact.Redactor{}
	core := application.New(registry(t), maintainConfig(base), resolver(red, nil), red)
	_, err := invoke(t, core, workflowFilesCreate.ID, "maintainer",
		`{"path":".github/workflows/a.yml","content":"x","message":"m","author":`+authorJSON+`}`, true)
	var failure *provider.Error
	if !errors.As(err, &failure) || failure.Original != nil || strings.Contains(err.Error(), "example.com") {
		t.Errorf("refusal = %v (%+v)", err, failure)
	}
}

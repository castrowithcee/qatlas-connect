package manage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

func TestConnectionTestLogsOutcomeWithoutAnswerAddressOrSecret(t *testing.T) {
	f := newBrowseFixture(t, nil)
	var class provider.Class
	var checkErr error
	svc := f.svc.WithConnectionCheck(func(context.Context, *config.Resolved) (provider.Class, error) {
		return class, checkErr
	})
	run := func(c provider.Class, e error) {
		t.Helper()
		class, checkErr = c, e
		got, warning, err := svc.TestConnection(context.Background(), "docs")
		if got != c || warning != "" || !errors.Is(err, e) {
			t.Errorf("TestConnection() = %q, %q, %v, want %q, no warning, %v", got, warning, err, c, e)
		}
	}
	run(provider.ClassOK, nil)
	run(provider.ClassTLS, nil)
	run("", errors.New("canary-answer from https://wiki.example.test"))
	run("", context.DeadlineExceeded)
	run(provider.ClassAuth, &provider.TestFailure{Class: provider.ClassAuth, Text: "canary-answer of its own"})
	if _, _, err := svc.TestConnection(context.Background(), "no-such-connection"); err == nil {
		t.Error("an unknown connection was tested")
	}

	files, err := filepath.Glob(filepath.Join(vault.New(filepath.Dir(f.path)).Dir(), "logs", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		logs.Write(data)
	}
	text := logs.String()
	for _, want := range []string{`"path":"tui"`, `"operation":"config.connection.test"`, `"connection":"docs"`,
		`"effect":"read"`, `"result":"success"`, `"result":"tls"`, `"result":"runtime"`, `"result":"timeout"`,
		`"result":"auth"`} {
		if !strings.Contains(text, want) {
			t.Errorf("log lacks %s:\n%s", want, text)
		}
	}
	if got := strings.Count(text, "config.connection.test"); got != 5 {
		t.Errorf("entries = %d, want 5", got)
	}
	for _, leak := range []string{"canary-answer", "wiki.example.test", "wiki-cred"} {
		if strings.Contains(text, leak) {
			t.Errorf("log holds %q:\n%s", leak, text)
		}
	}
}

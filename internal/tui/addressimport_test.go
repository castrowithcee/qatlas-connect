package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-kit/redact"
)

func TestImportPreviewNamesEveryAddress(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "export.yaml")
	mustNoError(t, os.WriteFile(file, []byte(`format: qatlas-config-export
format_version: 1
services:
  mail:
    provider: testmail
    addresses:
      receive: imaps://a.example.test:993
      send: smtps://a.example.test:465
`), 0o600))
	red := &redact.Redactor{}
	store := config.NewStore(filepath.Join(dir, "config.yaml"), mailCatalog{only: true})
	plan, err := manage.New(store, nil, connlog.SurfaceTUI, red).PlanImport(file, manage.ImportModeCreate)
	mustNoError(t, err)
	m := &Model{redactor: red, imp: &importState{}}
	lines := strings.Join(m.importPlanLines(plan, "", false), "\n")
	if !strings.Contains(lines, "receive imaps://a.example.test:993, send smtps://a.example.test:465") {
		t.Errorf("preview lacks the addresses:\n%s", lines)
	}
}

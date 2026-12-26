package manage

import (
	"context"
	"maps"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const addressSource = `version: 1
services:
  mail:
    provider: testmail
    addresses:
      receive: imaps://a.example.test:993
      send: smtps://a.example.test:465
credentials:
  key:
    type: vault
    provider: testmail
connections:
  work:
    service: mail
    credential: key
`

func mailTransferWorld(t *testing.T, text string) *transferWorld {
	t.Helper()
	w := newTransferWorld(t, text)
	w.store = config.NewStore(w.path, mailCatalog{})
	w.svc = New(w.store, w.secrets, connlog.SurfaceCLI, &redact.Redactor{}).WithVaultProcessSupport(false)
	return w
}

func TestExportImportAndRenameKeepEveryAddress(t *testing.T) {
	want := map[string]string{"receive": receiveAt, "send": sendAt}
	const named = "receive " + receiveAt + ", send " + sendAt
	src := mailTransferWorld(t, addressSource)
	v := vault.New(src.dir)
	src.secrets.vault = v
	if err := v.Set("key", "token", "synthetic-key", asking(secVaultPP)); err != nil {
		t.Fatal(err)
	}
	plain, _ := exportWithSecrets(t, src, SecretExport{ExportPassphrase: asking(secExportP)})

	other := `version: 1
services:
  mail:
    provider: testmail
    addresses:
      receive: imaps://b.example.test:993
      send: smtps://b.example.test:465
`
	for name, tc := range map[string]struct {
		target string
		mode   ImportMode
		want   map[string]string
		shown  string
	}{
		"create":    {"", ImportModeCreate, want, named},
		"overwrite": {other, ImportModeOverwrite, want, named},
		"merge": {other, ImportModeMerge,
			map[string]string{"receive": "imaps://b.example.test:993", "send": "smtps://b.example.test:465"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			dst := mailTransferWorld(t, tc.target)
			plan, err := dst.svc.PlanImportFile(ImportSource{Path: plain}, tc.mode, asking(secExportP))
			if err != nil {
				t.Fatal(err)
			}
			if got := plan.EntryAddresses(entry(plan, ImportServices, "mail")); got != tc.shown {
				t.Errorf("shown = %q, want %q", got, tc.shown)
			}
			if _, err := dst.svc.ApplyImportWith(grantedProof(t), plan, ImportOptions{SecretStore: config.CredentialTypeKeyring}); err != nil {
				t.Fatal(err)
			}
			if got := dst.load().Services["mail"].Addresses; !maps.Equal(got, tc.want) {
				t.Errorf("addresses = %v, want %v", got, tc.want)
			}
		})
	}

	rename, err := src.svc.PlanRename(RenameService, "mail", "post", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.svc.Rename(context.Background(), grantedProof(t), rename); err != nil {
		t.Fatal(err)
	}
	if got := src.load().Services["post"].Addresses; !maps.Equal(got, want) {
		t.Errorf("addresses after rename = %v", got)
	}
}

package tui

import "testing"

func TestImportPreviewNamesStoredSecrets(t *testing.T) {
	path := importFixture(t, exportWithout)
	v := plainImportTarget(t)
	mustNoError(t, v.m.secrets.Set("reader", "token-id", testExportCanary))
	v.startImport("")
	v.importTo(importPreview, path, false, 0)
	v.wantContains("takes over the secret already stored here: reader")
}

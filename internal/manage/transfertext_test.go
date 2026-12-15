package manage

import (
	"fmt"
	"strings"
	"testing"
)

func exportText(t *testing.T, w *transferWorld, opts *SecretExport) string {
	t.Helper()
	text, res, err := w.svc.ExportConfigText(ExportSelection{All: true, Defaults: true}, opts)
	if err != nil || res.Path != "" {
		t.Fatalf("ExportConfigText() = path %q, %v", res.Path, err)
	}
	return text
}

// The text of an export plans the same import as its file, whatever line breaks the terminal makes of it.
func TestTextPlansTheSameImportAsTheFile(t *testing.T) {
	w := secretsWorld(t)
	file, _ := exportWithSecrets(t, w, SecretExport{ExportPassphrase: asking(secExportP)})
	want, err := newTransferWorld(t, "").svc.PlanImportFile(ImportSource{Path: file}, ImportModeCreate, asking(secExportP))
	if err != nil {
		t.Fatal(err)
	}
	encrypted := exportText(t, w, &SecretExport{ExportPassphrase: asking(secExportP)})
	noValues(t, "the text", encrypted)
	for name, text := range map[string]string{
		"as copied":        encrypted,
		"carriage returns": strings.ReplaceAll(encrypted, "\n", "\r"),
		"windows":          "\r\n " + strings.ReplaceAll(encrypted, "\n", "\r\n") + "\r\n",
	} {
		got, err := newTransferWorld(t, "").svc.PlanImportFile(ImportSource{Text: text}, ImportModeCreate, asking(secExportP))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !got.SourceEncrypted || len(got.Entries) != len(want.Entries) || fmt.Sprint(got.SecretRoles) != fmt.Sprint(want.SecretRoles) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	plain := exportText(t, w, nil)
	noValues(t, "the text without secrets", plain)
	got, err := newTransferWorld(t, "").svc.PlanImportFile(ImportSource{Text: strings.ReplaceAll(plain, "\n", "\r")}, ImportModeCreate, nil)
	if err != nil || len(got.Entries) != len(want.Entries) {
		t.Errorf("without secrets = %v, %v", got, err)
	}
}

// A text cut off anywhere is refused before its passphrase is asked for, and so is a text that is no export.
func TestTextThatIsCutOffOrForeignIsRefused(t *testing.T) {
	w := secretsWorld(t)
	dst := newTransferWorld(t, "")
	never := func(string) (string, error) { t.Error("the passphrase was asked for"); return "", nil }
	for name, text := range map[string]string{
		"encrypted": exportText(t, w, &SecretExport{ExportPassphrase: asking(secExportP)}),
		"plain":     exportText(t, w, nil),
	} {
		lines := strings.SplitAfter(strings.TrimSpace(text), "\n")
		for n := 2; n < len(lines); n++ {
			cut := strings.Join(lines[:n], "")
			if _, err := dst.svc.PlanImportFile(ImportSource{Text: cut}, ImportModeCreate, never); err == nil || !strings.Contains(err.Error(), "incomplete") {
				t.Fatalf("%s cut after line %d = %v, want it refused as incomplete", name, n, err)
			}
		}
	}
	if _, err := dst.svc.PlanImportFile(ImportSource{Text: "two\nlines"}, ImportModeCreate, never); err == nil {
		t.Error("a foreign text was taken for an export")
	}
	if len(dst.raw()) != 0 {
		t.Error("a refused text wrote something")
	}
}

func TestTextNeverHoldsPlainSecrets(t *testing.T) {
	w := secretsWorld(t)
	for _, opts := range []SecretExport{{Unencrypted: true}, {}, {Unencrypted: true, ExportPassphrase: asking(secExportP)}} {
		if text, _, err := w.svc.ExportConfigText(ExportSelection{All: true}, &opts); err == nil || text != "" {
			t.Errorf("ExportConfigText(%+v) = %d characters, %v, want a refusal", opts.Unencrypted, len(text), err)
		}
	}
}

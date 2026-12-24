package manage

import (
	"context"
	"crypto/tls"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

func importCertsPEM(t *testing.T) string {
	t.Helper()
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.TLS = &tls.Config{}
	server.StartTLS()
	server.Close()
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
}

// importFileWithCertificates is overwriteFile without secrets, its service carrying certs.
func importFileWithCertificates(t *testing.T, certs string) string {
	t.Helper()
	var indented strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(certs), "\n") {
		indented.WriteString("            " + line + "\n")
	}
	text := "format: " + TransferFormat + "\nformat_version: 1\n" + `services:
    mail-svc:
        provider: mail
        base_url: https://mail.example.test
        ca_certificates: |
` + indented.String() + `credentials:
    mail-key:
        provider: mail
        type: vault
connections:
    mail:
        service: mail-svc
        credential: mail-key
`
	file := filepath.Join(t.TempDir(), "certs.yaml")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// An import brings the certificates of a service along, yet nothing approves the change: the imported
// connection stays open for a person, whether it replaced an approved one or is new to the approvals.
func TestImportWithCertificatesStaysOpen(t *testing.T) {
	for _, approved := range []bool{true, false} {
		ctx := context.Background()
		dst := newImportWorld(t, overwriteTarget)
		if err := dst.v.Set("mail-key", "api-key", secOldVault, asking(approvalPassphrase)); err != nil {
			t.Fatal(err)
		}
		if approved {
			if _, err := approval.Approve(dst.load(), dst.v, []string{"mail"}); err != nil {
				t.Fatal(err)
			}
		}
		certs := importCertsPEM(t)
		plan, err := dst.svc.PlanImportFile(ImportSource{Path: importFileWithCertificates(t, certs)}, ImportModeOverwrite, nil)
		if err != nil {
			t.Fatalf("PlanImportFile() = %v", err)
		}
		res, err := dst.svc.ApplyImportWith(grantedProof(t), plan, ImportOptions{SecretStore: config.CredentialTypeVault})
		if err != nil {
			t.Fatalf("ApplyImportWith() = %v", err)
		}
		if got := dst.load().Services["mail-svc"].CACertificates; strings.TrimSpace(got) != strings.TrimSpace(certs) {
			t.Fatalf("imported certificates = %q, want the file's", got)
		}
		out := dst.svc.ApproveImport(ctx, grantedProof(t), res, ApprovalDirectOnly)
		if len(out.Approved) != 0 || out.Err != nil {
			t.Fatalf("ApproveImport(direct) = %+v, want nothing approved", out)
		}
		var reason string
		for _, o := range out.Open {
			if o.Connection == "mail" {
				reason = o.Reason.String()
			}
		}
		if !strings.Contains(reason, approval.FieldCACertificates) {
			t.Errorf("open = %+v, want mail open for the certificates", out.Open)
		}
	}
}

// A file whose service holds text that is no certificate imports with a problem at the service, never
// echoing the text, and locks the connections that use it until it is corrected: nothing approves them.
func TestImportReportsInvalidCertificatesAsAProblem(t *testing.T) {
	ctx := context.Background()
	dst := newImportWorld(t, overwriteTarget)
	bad := "-----BEGIN " + "PRIVATE KEY-----\nQUJDREVGR0g=\n-----END " + "PRIVATE KEY-----\n"
	plan, err := dst.svc.PlanImportFile(ImportSource{Path: importFileWithCertificates(t, bad)}, ImportModeOverwrite, nil)
	if err != nil {
		t.Fatalf("PlanImportFile() = %v", err)
	}
	faults := entry(plan, ImportServices, "mail-svc").Faults
	if len(faults) != 1 || faults[0].Code != config.CodeInvalidCACertificates || faults[0].Field != "ca_certificates" {
		t.Fatalf("faults of the service = %+v, want the invalid certificates", faults)
	}
	if strings.Contains(fmt.Sprintf("%+v", faults), "QUJDREVGR0g") {
		t.Errorf("faults = %+v, echo the text", faults)
	}
	res, err := dst.svc.ApplyImportWith(grantedProof(t), plan, ImportOptions{SecretStore: config.CredentialTypeVault})
	if err != nil {
		t.Fatalf("ApplyImportWith() = %v", err)
	}
	if got := res.Locked(); len(got) != 1 || got[0] != "mail" {
		t.Errorf("Locked() = %v, want mail", got)
	}
	if out := dst.svc.ApproveImport(ctx, grantedProof(t), res, ApprovalDirectOnly); len(out.Approved) != 0 {
		t.Errorf("ApproveImport() approved %v, want nothing", out.Approved)
	}
}

// An export takes the certificates of a service along, and another installation imports exactly them.
func TestExportTakesCertificatesAlong(t *testing.T) {
	src := newImportWorld(t, overwriteTarget)
	plan, err := src.svc.PlanImportFile(ImportSource{Path: importFileWithCertificates(t, importCertsPEM(t))}, ImportModeOverwrite, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.svc.ApplyImportWith(grantedProof(t), plan, ImportOptions{SecretStore: config.CredentialTypeVault}); err != nil {
		t.Fatal(err)
	}
	certs := src.load().Services["mail-svc"].CACertificates
	out := filepath.Join(t.TempDir(), "export.yaml")
	if _, err := src.svc.ExportConfig(grantedProof(t), ExportSelection{All: true}, out); err != nil {
		t.Fatal(err)
	}
	dst := newImportWorld(t, "")
	if plan, err = dst.svc.PlanImportFile(ImportSource{Path: out}, ImportModeOverwrite, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.svc.ApplyImportWith(grantedProof(t), plan, ImportOptions{SecretStore: config.CredentialTypeVault}); err != nil {
		t.Fatal(err)
	}
	if got := dst.load().Services["mail-svc"].CACertificates; certs == "" || got != certs {
		t.Errorf("certificates after export and import = %q, want %q", got, certs)
	}
}

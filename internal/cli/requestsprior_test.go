package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/accessrequest"
	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

const priorPassphrase = "synthetic-passphrase-9c41"

const priorConfig = `version: 4
services:
  wiki:
    provider: bookstack
    base_url: https://wiki.example.invalid
credentials:
  wiki-vault:
    type: vault
connections:
  wiki:
    id: 0123456789abcdef0123456789abcdef
    service: wiki
    credential: wiki-vault
    effects: [read]
`

// priorRequestKinds are the two requests that change a connection, with the flags that accept them.
var priorRequestKinds = []struct {
	name  string
	kind  accessrequest.Kind
	tool  string
	flags []string
}{
	{"offer", accessrequest.KindAddTools, "bookstack.pages.update", []string{"--as", "effect"}},
	{"remove", accessrequest.KindRemoveTools, "bookstack.pages.list", []string{"--as", "tools"}},
}

// priorWorld is an encrypted, unlocked vault that approved the connection "wiki", and options using it.
func priorWorld(t *testing.T) (dir string, opts *Options, v *vault.Vault) {
	t.Helper()
	dir = vaultCredentialFixture(t)
	if err := os.WriteFile(configIn(dir), []byte(priorConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	v = seedEncryptedVault(t, dir, "wiki-vault", "token-id", "synthetic-id", priorPassphrase)
	approvePrior(t, dir, v)
	red := &redact.Redactor{}
	opts = &Options{Redactor: red, Secrets: secret.NewWith(os.Getenv, secret.NewMemoryStore(),
		secret.NewFile(dir+"/"+secret.FileName), red).WithVault(v, kitvault.ReadPassphrase)}
	withVaultPassphrase(t, func(string) (string, error) { return priorPassphrase, nil })
	return dir, opts, v
}

// priorNow is when priorRequest files a request; a test with a clock of its own sets it.
var priorNow = time.Now

func approvePrior(t *testing.T, dir string, v *vault.Vault) {
	t.Helper()
	cfg, err := config.Load(configIn(dir), sharedRegistry())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := approval.Approve(cfg, v, nil); err != nil {
		t.Fatal(err)
	}
}

// priorRequest files a request of the kind for a connection and returns its ID.
func priorRequest(t *testing.T, dir, conn string, kind accessrequest.Kind, tool string) string {
	t.Helper()
	reg := sharedRegistry()
	cfg, err := config.Load(configIn(dir), reg)
	if err != nil {
		t.Fatal(err)
	}
	src, err := manage.NewRequestSource(configIn(dir), reg)
	if err != nil {
		t.Fatal(err)
	}
	out, err := src.Queue.Add(accessrequest.Env{Config: cfg, Tools: src.Tools, Now: priorNow()}, accessrequest.Input{
		Kind: kind, Connection: conn, ConnectionID: cfg.Connections[conn].ID, Tools: []string{tool}, Reason: "synthetic",
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.Request.ID
}

func priorAccept(t *testing.T, opts *Options, dir, id string, flags []string) (requestDecisionDocument, string) {
	t.Helper()
	withInteractive(t, true)
	args := append([]string{"requests", "approve", id, "--config", configIn(dir), "--output", "json"}, flags...)
	code, stdout, stderr := runWithInput(t, opts, "", args...)
	if code != exitOK {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	var doc requestDecisionDocument
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%q: %v", stdout, err)
	}
	return doc, stderr
}

func priorStillOpen(t *testing.T, dir string, v *vault.Vault, conn string) bool {
	t.Helper()
	cfg, err := config.Load(configIn(dir), sharedRegistry())
	if err != nil {
		t.Fatal(err)
	}
	report, err := approval.Pending(cfg, v)
	if err != nil {
		t.Fatal(err)
	}
	_, open := manage.OpenChange(report, conn)
	return open
}

// A connection that is open already stays open when the request is accepted, and the command says so before
// it asks for anything.
func TestRequestsApproveLeavesAnAlreadyOpenConnectionOpen(t *testing.T) {
	for _, k := range priorRequestKinds {
		for _, edit := range []string{"hand-widened", "new-foreign"} {
			dir, opts, v := priorWorld(t)
			conn := "wiki"
			data, _ := os.ReadFile(configIn(dir))
			if edit == "hand-widened" {
				data = []byte(strings.Replace(string(data), "effects: [read]", "effects: [read, delete]", 1))
			} else {
				conn = "foreign"
				data = append(data, []byte("  foreign:\n    id: fedcba9876543210fedcba9876543210\n    service: other\n    credential: wiki-vault\n    effects: [read]\n")...)
				data = []byte(strings.Replace(string(data), "credentials:", "  other:\n    provider: bookstack\n    base_url: https://other.example.invalid\ncredentials:", 1))
			}
			if err := os.WriteFile(configIn(dir), data, 0o600); err != nil {
				t.Fatal(err)
			}
			id := priorRequest(t, dir, conn, k.kind, k.tool)
			doc, stderr := priorAccept(t, opts, dir, id, k.flags)
			if doc.Approval.State != "open" || !strings.Contains(stderr, "already open for approval") {
				t.Errorf("%s/%s: approval %+v, stderr %q, want open and said before", k.name, edit, doc.Approval, stderr)
			}
			if !priorStillOpen(t, dir, v, conn) {
				t.Errorf("%s/%s: the connection was approved", k.name, edit)
			}
		}
	}
}

func TestRequestsApproveApprovesAConnectionThatWasNotOpen(t *testing.T) {
	for _, k := range priorRequestKinds {
		dir, opts, v := priorWorld(t)
		id := priorRequest(t, dir, "wiki", k.kind, k.tool)
		doc, stderr := priorAccept(t, opts, dir, id, k.flags)
		if doc.Approval.State != "approved" || !strings.Contains(stderr, "approved in the same step") {
			t.Errorf("%s: approval %+v, stderr %q, want approved and said before", k.name, doc.Approval, stderr)
		}
		if priorStillOpen(t, dir, v, "wiki") {
			t.Errorf("%s: the connection is still open", k.name)
		}
	}
}

// A locked vault cannot tell, so the command promises nothing before the passphrase.
func TestRequestsApproveOnALockedVaultPromisesNothing(t *testing.T) {
	for _, k := range priorRequestKinds {
		dir, _, _ := priorWorld(t)
		red := &redact.Redactor{}
		opts := &Options{Redactor: red, Secrets: secret.NewWith(os.Getenv, secret.NewMemoryStore(),
			secret.NewFile(dir+"/"+secret.FileName), red).WithVault(vault.New(dir), kitvault.ReadPassphrase)}
		id := priorRequest(t, dir, "wiki", k.kind, k.tool)
		withVaultPassphrase(t, sequencedPassphrases(priorPassphrase))
		_, stderr := priorAccept(t, opts, dir, id, k.flags)
		if !strings.Contains(stderr, "is not known") || strings.Contains(stderr, "approved in the same step\n") {
			t.Errorf("%s: stderr %q, want a conditional note", k.name, stderr)
		}
	}
}

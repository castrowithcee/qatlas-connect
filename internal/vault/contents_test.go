package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// contentsVault is an unlocked vault with the approved connection wiki.
func contentsVault(t *testing.T) *Vault {
	t.Helper()
	lowWorkFactor(t)
	v := New(t.TempDir())
	if err := v.Set("wiki-reader", "token", "synthetic-token", offering("s3cret-phrase")); err != nil {
		t.Fatal(err)
	}
	if err := v.Approve([]Scope{wikiScope()}); err != nil {
		t.Fatal(err)
	}
	return v
}

// Approvals anyone who can write the directory encrypts to the public recipient carry no valid check value, so
// they are an error and approve nothing.
func TestReadContentsRefusesForgedApprovals(t *testing.T) {
	v := contentsVault(t)
	key := testKey(t, v)
	contents, _, err := ReadContents(v.Dir(), key, nil)
	if err != nil || !contents.ApprovalsFile || !contents.Bindings.Allows(wikiScope(), "wiki-reader") {
		t.Fatalf("ReadContents() = %+v, %v, want the approval", contents.Bindings, err)
	}
	wider := wikiScope()
	wider.Effects = append(wider.Effects, "delete")
	id := contents.Bindings.IDs["wiki-reader"]
	forged := bytes.ReplaceAll(readSealed(t, v, approvalsFile), []byte(Fingerprint(wikiScope(), id)),
		[]byte(Fingerprint(wider, id)))
	recipient, err := os.ReadFile(filepath.Join(v.Dir(), recipientFile))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := encryptToRecipient(string(forged), recipient)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v.Dir(), approvalsFile), sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	contents, _, err = ReadContents(v.Dir(), key, nil)
	if !errors.Is(err, ErrApprovalsTampered) || len(contents.Secrets) != 0 || len(contents.Bindings.Approvals) != 0 {
		t.Fatalf("ReadContents() of forged approvals = %+v, %v, want ErrApprovalsTampered alone", contents, err)
	}
}

// Approvals an earlier release left in the document count only where they were held since the unlock, and not at
// all once approvals.age exists.
func TestReadContentsTakesNoApprovalFromTheDocument(t *testing.T) {
	v := contentsVault(t)
	key := testKey(t, v)
	approvals, err := v.Approvals()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(v.Dir(), approvalsFile)
	sealed, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	doc := heldDocument(t, v)
	doc.Approvals = map[string]Approval{"wiki": approvals["wiki"]}
	writeSecretsDoc(t, v, doc)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	fingerprint := approvals["wiki"].Fingerprint
	for name, tc := range map[string]struct {
		earlier map[string]string
		want    bool
	}{
		"not held":       {nil, false},
		"held":           {map[string]string{"wiki": fingerprint}, true},
		"held otherwise": {map[string]string{"wiki": "synthetic-fingerprint"}, false},
		"another held":   {map[string]string{"crm": fingerprint}, false},
	} {
		contents, _, err := ReadContents(v.Dir(), key, tc.earlier)
		if err != nil || contents.ApprovalsFile || contents.Bindings.Allows(wikiScope(), "wiki-reader") != tc.want {
			t.Errorf("%s: ReadContents() = %+v, %v, want approved %v", name, contents.Bindings, err, tc.want)
		}
	}

	if err := os.WriteFile(file, sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Revoke([]string{"wiki"}); err != nil {
		t.Fatal(err)
	}
	doc = heldDocument(t, v)
	doc.Approvals = map[string]Approval{"wiki": approvals["wiki"]}
	writeSecretsDoc(t, v, doc)
	contents, _, err := ReadContents(v.Dir(), key, map[string]string{"wiki": fingerprint})
	if err != nil || !contents.ApprovalsFile || len(contents.Bindings.Approvals) != 0 {
		t.Fatalf("ReadContents() with approvals.age = %+v, %v, want nothing approved", contents.Bindings, err)
	}
}

// The state ReadContents returns is the one of the files, pending entries included, and every kind of change
// differs from it.
func TestFilesStateFollowsEveryFile(t *testing.T) {
	v := contentsVault(t)
	if err := New(filepath.Dir(v.Dir())).Set("crm", "token", "synthetic-crm", nil); err != nil {
		t.Fatal(err)
	}
	contents, state, err := ReadContents(v.Dir(), testKey(t, v), nil)
	if err != nil || contents.Secrets["crm"]["token"] != "synthetic-crm" {
		t.Fatalf("ReadContents() = %v, want the queued secret", err)
	}
	same := func() bool {
		t.Helper()
		now, err := FilesStateOf(v.Dir())
		if err != nil {
			t.Fatal(err)
		}
		return now == state
	}
	if !same() {
		t.Fatal("the state is not the one of the files after they were read")
	}
	pending := filepath.Join(v.Dir(), pendingDir)
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(v.Dir(), name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(pending, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{recipientFile, keyFile, secretsFile, approvalsFile, plainFile, pendingDir + "/00.age"} {
		before, readErr := os.ReadFile(filepath.Join(v.Dir(), name))
		write(name, []byte("synthetic"))
		if same() {
			t.Errorf("a changed %s leaves the state", name)
		}
		if err := os.Remove(filepath.Join(v.Dir(), name)); err != nil {
			t.Fatal(err)
		}
		if missing := readErr != nil; same() != missing {
			t.Errorf("without %s the state is the same: %v, want %v", name, !missing, missing)
		}
		if readErr == nil {
			write(name, before)
		}
		if !same() {
			t.Errorf("%s put back differs from the state", name)
		}
	}
	// A write under way is no entry yet.
	write(pendingDir+"/.00.age.1.tmp", nil)
	if !same() {
		t.Error("a temporary file changes the state")
	}
}

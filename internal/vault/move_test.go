package vault

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
)

// earlierKey returns the X25519 key the passphrase opens in the key file of a vault that has not moved yet,
// as a vault process started before the move holds it.
func earlierKey(t *testing.T, v *Vault, passphrase string) *kitvault.Key {
	t.Helper()
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(v.keyPath())
	if err != nil {
		t.Fatal(err)
	}
	r, err := age.Decrypt(bytes.NewReader(data), id)
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	key, err := kitvault.ParseKey(strings.TrimSpace(string(text)))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// moved reports whether the vault's recipient is a hybrid one.
func moved(t *testing.T, v *Vault) bool {
	t.Helper()
	recipient, err := v.Recipient()
	if err != nil {
		t.Fatal(err)
	}
	return strings.HasPrefix(recipient, "age1pq1")
}

// appendSigned appends one entry to the invocation log of v, signed with the log key v derives.
func appendSigned(t *testing.T, v *Vault, operation string) {
	t.Helper()
	key, err := v.LogKey()
	if err != nil {
		t.Fatal(err)
	}
	defer key.Clear()
	err = invokelog.New(v.Dir(), 0).WithKey(key).Append(invokelog.Fields{Path: "cli", Operation: operation,
		Effect: "read", Result: "success"})
	if err != nil {
		t.Fatal(err)
	}
}

// wantIntactLog fails unless every entry of the invocation log of v checks under the log key v derives.
func wantIntactLog(t *testing.T, v *Vault, entries int) {
	t.Helper()
	key, err := v.LogKey()
	if err != nil {
		t.Fatal(err)
	}
	defer key.Clear()
	report, err := invokelog.VerifyWith(v.Dir(), key)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, day := range report.Days {
		total += day.Entries
		if day.Changed != 0 || day.Unverified != 0 || day.Unchecked != 0 {
			t.Errorf("log day %s = %+v, want every entry checked and valid", day.Date, day)
		}
	}
	if report.Broken || !report.Checked || total != entries {
		t.Fatalf("log report = %+v, want %d intact, checked entries", report, entries)
	}
}

// A vault process that holds the key from before the move reads the secrets and settings of the vault as it
// was, as an unlock does that keeps the X25519 key on a file system without hard links, and approves none of
// the connections the document of an earlier release names. The log it signed and the log written after the
// move form one chain that checks under the moved key, in the process that moved the vault and in a later one.
func TestMoveKeepsTheLogChain(t *testing.T) {
	for _, release := range compatReleases {
		t.Run(release, func(t *testing.T) {
			v, meta := copyCompat(t, release, "encrypted", false)
			process, err := OpenWithKey(v.Dir(), earlierKey(t, v, meta.Passphrase))
			if err != nil {
				t.Fatal(err)
			}
			if err := process.Relabel(); err != nil {
				t.Fatal(err)
			}
			wantCompatSecrets(t, process)
			if s, err := process.Settings(); err != nil || s != compatSettings {
				t.Errorf("Settings() = %+v, %v", s, err)
			}
			if slices.Contains(documentApprovalReleases, release) {
				wantRefused(t, process, "before the move", meta.Scopes...)
			}
			appendSigned(t, process, "op.before")
			if _, err := v.Unlock(meta.Passphrase); err != nil {
				t.Fatal(err)
			}
			if !moved(t, v) {
				t.Fatal("the unlock did not move the vault to a hybrid key")
			}
			appendSigned(t, v, "op.after")
			wantIntactLog(t, v, 2)
			later := New(filepath.Dir(v.Dir()))
			if _, err := later.Unlock(meta.Passphrase); err != nil {
				t.Fatal(err)
			}
			wantIntactLog(t, later, 2)
		})
	}
}

// A move that ends after its first step, here because the previous key file cannot be written, leaves the
// vault open with the hybrid key beside the earlier one and its settings, agent tokens, approvals and log key,
// and a token created then still holds once the next unlock completes the move.
func TestInterruptedMoveKeepsWorking(t *testing.T) {
	for _, release := range compatReleases {
		t.Run(release, func(t *testing.T) { interruptMove(t, release) })
	}
}

func interruptMove(t *testing.T, release string) {
	v, meta := copyCompat(t, release, "encrypted", false)
	// A directory in place of the previous key file makes its write fail.
	blocker := filepath.Join(v.Dir(), previousFile)
	if err := os.MkdirAll(filepath.Join(blocker, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Unlock(meta.Passphrase); err != nil {
		t.Fatalf("Unlock() of an interrupted move = %v, want the vault open", err)
	}
	if moved(t, v) || testKey(t, v).Previous() == nil {
		t.Fatal("the interrupted move did not stop after its first step")
	}
	approveCompat(t, v, meta, release)
	wantCompatContent(t, v, meta)
	appendSigned(t, v, "op.interrupted")
	token, err := v.CreateToken("agent-b", []string{"conn-a"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(blocker); err != nil {
		t.Fatal(err)
	}
	next := New(filepath.Dir(v.Dir()))
	if _, err := next.Unlock(meta.Passphrase); err != nil {
		t.Fatal(err)
	}
	if !moved(t, next) {
		t.Fatal("the next unlock did not complete the move")
	}
	wantCompatContent(t, next, meta)
	tokens, err := next.Tokens()
	if err != nil || !slices.ContainsFunc(tokens, func(tk Token) bool { return tk.Value == token.Value }) {
		t.Fatalf("Tokens() after the completed move = %d tokens, %v, want the one created before", len(tokens), err)
	}
	appendSigned(t, next, "op.moved")
	wantIntactLog(t, next, 2)
}

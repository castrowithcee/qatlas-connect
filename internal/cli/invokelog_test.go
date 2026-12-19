package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// loggedEntry is a log line decoded with its check value.
type loggedEntry struct {
	invokelog.Entry
	MAC string `json:"mac"`
}

// logEntries returns every line of the invocation log below dir, the configuration directory, decoded.
func logEntries(t *testing.T, dir string) ([]loggedEntry, [][]byte) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, vault.DirName, "logs", "*.jsonl"))
	var entries []loggedEntry
	var lines [][]byte
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
			if line == "" {
				continue
			}
			var entry loggedEntry
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				t.Fatalf("log line %q: %v", line, err)
			}
			entries, lines = append(entries, entry), append(lines, []byte(line))
		}
	}
	return entries, lines
}

func logFields(operation string) invokelog.Fields {
	return invokelog.Fields{Path: "cli", Operation: operation, Effect: "read", Result: "success",
		Duration: time.Millisecond}
}

// verifyJSON runs 'vault logs verify --output json' in a run of its own and decodes its report.
func verifyJSON(t *testing.T, dir string) (int, logsVerifyDocument, string) {
	t.Helper()
	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "logs", "verify", "--config", configIn(dir),
		"--output", "json")
	var doc logsVerifyDocument
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("verify: exit %d, stdout %q, stderr %q: %v", code, stdout, stderr, err)
	}
	return code, doc, stderr
}

// A vault unlocked in this very process signs the entries this process writes; one locked without a vault
// process leaves them unverified, and the chain runs on through both. verify, which never asks for the
// passphrase, then checks the chain alone and reports the check values as not checked; with the vault
// unlocked in its own process it checks them too.
func TestInvokeLogSignsWithAVaultUnlockedHere(t *testing.T) {
	dir := vaultCredentialFixture(t)
	seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, "s3cret-phrase")
	// All entries share one instant so that a run across midnight UTC still writes a single day file.
	at := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	logger := invokelog.New(filepath.Join(dir, vault.DirName), 90).WithClock(func() time.Time { return at })

	locked := invokeLogWriter{logger: logger, vault: vault.New(dir)}
	if err := locked.Append(logFields("op.locked")); err != nil {
		t.Fatalf("Append() while locked = %v, want no warning", err)
	}
	unlockedVault := vault.New(dir)
	if _, err := unlockedVault.Unlock("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	unlocked := invokeLogWriter{logger: logger, vault: unlockedVault}
	for _, op := range []string{"op.one", "op.two"} {
		if err := unlocked.Append(logFields(op)); err != nil {
			t.Fatalf("Append() while unlocked = %v", err)
		}
	}
	if err := locked.Append(logFields("op.locked.again")); err != nil {
		t.Fatal(err)
	}

	entries, lines := logEntries(t, dir)
	if len(entries) != 4 || entries[0].MAC != "" || entries[1].MAC == "" || entries[2].MAC == "" || entries[3].MAC != "" {
		t.Fatalf("entries = %+v, want unsigned, signed, signed, unsigned", entries)
	}
	for _, line := range lines {
		if strings.Contains(string(line), "AGE-SECRET-KEY") || strings.Contains(string(line), canaryVault) {
			t.Fatalf("a log line holds key material or a secret: %s", line)
		}
	}

	code, doc, stderr := verifyJSON(t, dir)
	if code != exitOK || doc.Broken || doc.MACCheck != macVaultLocked || len(doc.Days) != 1 ||
		doc.Days[0].Unverified != 2 || doc.Days[0].Unchecked != 2 || stderr != "" {
		t.Fatalf("verify while locked: exit %d, report %+v, stderr %q", code, doc, stderr)
	}

	checker, macCheck, done := logChecker(context.Background(), unlockedVault, func(w string) { t.Errorf("warning %q", w) })
	defer done()
	report, err := invokelog.VerifyWith(unlockedVault.Dir(), checker)
	if err != nil || macCheck != macChecked || report.Broken || report.Days[0].Unchecked != 0 || report.Days[0].Changed != 0 {
		t.Fatalf("VerifyWith(unlocked) = %+v, %q, %v, want every check value checked", report, macCheck, err)
	}

	// A changed signed entry is found once the check values are checked, the last signed one included.
	files, _ := filepath.Glob(filepath.Join(dir, vault.DirName, "logs", "*.jsonl"))
	data, _ := os.ReadFile(files[0])
	tampered := strings.Replace(string(data), `"operation":"op.two"`, `"operation":"op.TWO"`, 1)
	if err := os.WriteFile(files[0], []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err = invokelog.VerifyWith(unlockedVault.Dir(), checker)
	if err != nil || !report.Broken || report.Days[0].Changed != 1 {
		t.Fatalf("VerifyWith(tampered) = %+v, %v, want one changed entry", report, err)
	}
}

// Without an encrypted vault there is no key to sign with, and nothing to check with either.
func TestInvokeLogStaysUnsignedWithoutAnEncryptedVault(t *testing.T) {
	dir := vaultCredentialFixture(t)
	code, stdout, stderr := runWithInput(t, &Options{}, "", "invoke", "bookstack.pages.nope", "--config", configIn(dir))
	if code == exitOK || strings.Contains(stderr, "warning") {
		t.Fatalf("invoke: exit %d, stdout %q, stderr %q, want the unknown operation and no warning", code, stdout, stderr)
	}
	entries, _ := logEntries(t, dir)
	if len(entries) != 1 || entries[0].MAC != "" {
		t.Fatalf("entries = %+v, want one unsigned entry", entries)
	}
	code, doc, _ := verifyJSON(t, dir)
	if code != exitOK || doc.MACCheck != macNoVaultKey || doc.Days[0].Unverified != 1 {
		t.Fatalf("verify: exit %d, report %+v", code, doc)
	}
}

// A retention cut is a line of the log but no invocation: verify counts it as neither unverified nor
// unchecked, signed or not, in the text output and in JSON.
func TestLogsVerifyCountsOnlyInvocationsAsUnverified(t *testing.T) {
	id, err := kitvault.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	key, err := invokelog.DeriveKey(id)
	if err != nil {
		t.Fatal(err)
	}
	for name, signer := range map[string]*invokelog.Key{"unsigned": nil, "signed": key} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			logs := filepath.Join(dir, vault.DirName)
			at := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
			logger := invokelog.New(logs, 90).WithClock(func() time.Time { return at }).WithKey(signer)
			if err := logger.Append(logFields("op.one")); err != nil {
				t.Fatal(err)
			}
			at = time.Date(2026, 9, 1, 8, 0, 0, 0, time.UTC)
			if err := logger.Append(logFields("op.two")); err != nil {
				t.Fatal(err)
			}
			entries, lines := logEntries(t, dir)
			if len(lines) != 2 || !strings.Contains(string(lines[0]), `"kind":"retention-cut"`) ||
				(entries[0].MAC != "") != (signer != nil) {
				t.Fatalf("lines = %s, want a retention cut and an entry, signed as the logger is", lines)
			}
			// Without a vault key nothing is checked: the entry is unverified or unchecked, the cut neither.
			unverified, unchecked, row := 1, 0, "2026-09-01,1,1,0,0,0,0"
			if signer != nil {
				unverified, unchecked, row = 0, 1, "2026-09-01,1,0,1,0,0,0"
			}
			code, doc, stderr := verifyJSON(t, dir)
			if code != exitOK || doc.Broken || len(doc.Days) != 1 || doc.Days[0].Entries != 1 ||
				doc.Days[0].Unverified != unverified || doc.Days[0].Unchecked != unchecked || stderr != "" {
				t.Fatalf("verify JSON: exit %d, report %+v, stderr %q", code, doc, stderr)
			}
			code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "logs", "verify", "--config", configIn(dir))
			if code != exitOK || stderr != "" || !strings.Contains(stdout, row) {
				t.Fatalf("verify text: exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
		})
	}
}

// tearDay cuts the end off the day file of 2026-03-01 under dir, as a crash while writing would.
func tearDay(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, vault.DirName, "logs", "2026-03-01.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data[:len(data)-30], 0o600); err != nil {
		t.Fatal(err)
	}
}

// A last line a crash tore off is closed by the next entry: verify reports it per day as damaged and keeps
// the exit code and the chain intact.
func TestLogsVerifyReportsATornLineAsDamaged(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	logger := invokelog.New(filepath.Join(dir, vault.DirName), 90).WithClock(func() time.Time { return at })
	for _, op := range []string{"op.one", "op.two"} {
		if err := logger.Append(logFields(op)); err != nil {
			t.Fatal(err)
		}
	}
	tearDay(t, dir)
	at = at.Add(time.Hour)
	if err := logger.Append(logFields("op.three")); err != nil {
		t.Fatal(err)
	}
	code, doc, _ := verifyJSON(t, dir)
	if code != exitOK || doc.Broken || len(doc.Days) != 1 || doc.Days[0].Damaged != 1 || doc.Days[0].Problem != "" {
		t.Fatalf("verify JSON: exit %d, report %+v", code, doc)
	}
	code, stdout, _ := runWithInput(t, &Options{}, "", "vault", "logs", "verify", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stdout, "damaged") || !strings.Contains(stdout, "2026-03-01,2,2,0,1,0,0") {
		t.Fatalf("verify text: exit %d, stdout %q", code, stdout)
	}
}

//go:build linux || darwin

package vaultproc

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
	"golang.org/x/crypto/ssh"
)

// The vault process uses a secret only for a connection the vault approved as it is now, finds nothing where it holds
// nothing, and checks without a value.
func TestServerUsesSecretsOnlyForApprovedConnections(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{})
	ctx := withTimeout(t)

	if value, found, err := usedSecret(t, client, "wiki", "token", tv.scope); err != nil || !found || value != testSecret {
		t.Fatalf("the secret = %q, %v, %v", value, found, err)
	}
	if err := client.Check(ctx, tv.scope); err != nil {
		t.Fatalf("Check() = %v", err)
	}
	if _, found, err := usedSecret(t, client, "wiki", "other-role", tv.scope); err != nil || found {
		t.Fatalf("the secret of a role not held = %v, %v, want not found", found, err)
	}
	wider := tv.scope
	wider.Effects = []string{"read", "delete"}
	if _, _, err := usedSecret(t, client, "wiki", "token", wider); !errors.Is(err, vault.ErrApprovalRequired) {
		t.Fatalf("the secret for a changed connection = %v, want ErrApprovalRequired", err)
	}
	if err := client.Check(ctx, wider); !errors.Is(err, vault.ErrApprovalRequired) {
		t.Fatalf("Check() for a changed connection = %v, want ErrApprovalRequired", err)
	}
	other := tv.scope
	other.Credential = "crm"
	if _, _, err := usedSecret(t, client, "wiki", "token", other); !errors.Is(err, vault.ErrApprovalRequired) {
		t.Fatalf("the secret of another credential than the connection reads = %v, want ErrApprovalRequired", err)
	}
}

// Whether the process holds a secret it answers without the secret, and to the connections alone that may get it.
func TestServerTellsWhetherItHoldsASecret(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{})
	ctx := withTimeout(t)
	wider, other := tv.scope, tv.scope
	wider.Effects, other.Credential = []string{"read", "delete"}, "crm"
	for name, test := range map[string]struct {
		credential, role string
		scope            *vault.Scope
		answer           string
		err              error
	}{
		"held":               {"wiki", "token", &tv.scope, `{"found":true}`, nil},
		"another role":       {"wiki", "other-role", &tv.scope, `{}`, nil},
		"no entry":           {"none", "token", &tv.scope, `{}`, nil},
		"changed connection": {"wiki", "token", &wider, "", vault.ErrApprovalRequired},
		"another credential": {"wiki", "token", &other, "", vault.ErrApprovalRequired},
		"no connection":      {"wiki", "token", nil, "", vault.ErrApprovalRequired},
		"no role":            {"wiki", "", &tv.scope, "", errInvalidRequest},
	} {
		var answer json.RawMessage
		req := secretRequest{Credential: test.credential, Role: test.role, Scope: test.scope}
		if err := client.call(ctx, opHolds, req, &answer); !errors.Is(err, test.err) || string(answer) != test.answer {
			t.Errorf("%s: %s, %v, want %s, %v", name, answer, err, test.answer, test.err)
		}
		if test.scope == nil || test.role == "" {
			continue
		}
		if _, used, err := usedSecret(t, client, test.credential, test.role, *test.scope); !errors.Is(err, test.err) ||
			used != (name == "held") {
			t.Errorf("%s: a call finds a secret = %t, %v, want the same as holds", name, used, err)
		}
		if found, err := client.Holds(ctx, test.credential, test.role, *test.scope); found != (name == "held") ||
			!errors.Is(err, test.err) {
			t.Errorf("%s: Holds() = %t, %v", name, found, err)
		}
	}
}

// Only a call or a holds restarts the idle period; a lock overwrites what the process holds, and a locked process
// answers nothing.
func TestServerTouchesOnUseAndLocks(t *testing.T) {
	tv := newTestVault(t)
	server, client := tv.serve(t, ServerOptions{IdleTimeout: time.Hour})
	ctx := withTimeout(t)
	first, err := client.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if err := client.Check(ctx, tv.scope); err != nil {
		t.Fatal(err)
	}
	if st, _ := client.Status(ctx); !st.LocksAt.Equal(first.LocksAt) {
		t.Fatalf("a check moved the lock time from %v to %v", first.LocksAt, st.LocksAt)
	}
	before := first.LocksAt
	for name, ask := range map[string]func() error{
		"call":  func() error { _, _, err := usedSecret(t, client, "wiki", "token", tv.scope); return err },
		"holds": func() error { _, err := client.Holds(ctx, "wiki", "token", tv.scope); return err },
	} {
		time.Sleep(20 * time.Millisecond)
		if err := ask(); err != nil {
			t.Fatal(err)
		}
		st, _ := client.Status(ctx)
		if !st.LocksAt.After(before) {
			t.Fatalf("a %s left the lock time at %v", name, st.LocksAt)
		}
		before = st.LocksAt
	}
	if first.PID != os.Getpid() || first.Update != "" {
		t.Errorf("Status() = %+v, want this process and no update setting without a handover", first)
	}
	if err := client.Lock(ctx); err != nil {
		t.Fatalf("Lock() = %v", err)
	}
	select {
	case <-server.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the server still serves after the lock")
	}
	if _, err := client.Holds(ctx, "wiki", "token", tv.scope); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("Holds() after the lock = %v, want ErrNotRunning", err)
	}
	if _, _, err := usedSecret(t, client, "wiki", "token", tv.scope); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("a call after the lock = %v, want ErrNotRunning", err)
	}
}

// A process that hands over reports the update setting it reads from settings.age with its own key, as an
// operation of its own beside the kit's status.
func TestStatusReportsTheUpdateSetting(t *testing.T) {
	tv := newTestVault(t)
	signer := releasetest.NewSigner(t)
	_, client := tv.serve(t, ServerOptions{TrustedKeys: []ssh.PublicKey{signer.PublicKey()},
		ConfigPath: filepath.Join(tv.dir, "config.yaml")})
	ctx := withTimeout(t)
	if st, err := client.Status(ctx); err != nil || st.Update != vault.UpdateHandover || st.SettingsUntrusted {
		t.Fatalf("Status() = %+v, %v, want handover", st, err)
	}
	if err := tv.vault.SetUpdateBehaviour(vault.UpdateLock); err != nil {
		t.Fatal(err)
	}
	if st, err := client.Status(ctx); err != nil || st.Update != vault.UpdateLock {
		t.Fatalf("Status() = %+v, %v, want lock", st, err)
	}
	if err := os.WriteFile(filepath.Join(tv.vault.Dir(), "settings.age"), []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if st, err := client.Status(ctx); err != nil || st.Update != vault.UpdateLock || !st.SettingsUntrusted {
		t.Fatalf("Status() with an untrusted settings.age = %+v, %v, want lock and untrusted", st, err)
	}
}

// The process signs the log it keeps with the log key it derives from the vault's key, checks stored lines
// without answering with the key, refuses invalid fields, and a process without a log refuses log requests.
func TestServerSignsTheLogItKeeps(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{KeepLog: true, RetentionDays: 90})
	ctx := withTimeout(t)
	entry := invokelog.Fields{Path: "mcp", Client: &invokelog.ClientInfo{Name: "client", Version: "1"},
		Operation: "bookstack.pages.list", Version: 1, Connection: "wiki", Effect: "read", Result: "success",
		Duration: 12 * time.Millisecond, Session: "fedcba9876543210", ReqBytes: new(int64), RespBytes: new(int64)}
	for i := 0; i < 3; i++ {
		if err := client.Log(ctx, entry); err != nil {
			t.Fatalf("Log() = %v", err)
		}
	}
	files, _ := filepath.Glob(filepath.Join(tv.vault.Dir(), "logs", "*.jsonl"))
	var lines [][]byte
	for _, file := range files {
		data, _ := os.ReadFile(file)
		for _, line := range bytes.Split(bytes.TrimRight(data, "\n"), []byte("\n")) {
			lines = append(lines, line)
		}
	}
	key, err := invokelog.DeriveKey(tv.key)
	if err != nil {
		t.Fatal(err)
	}
	report, err := invokelog.VerifyWith(tv.vault.Dir(), key)
	if err != nil || len(lines) != 3 || report.Broken || report.Days[0].Unverified != 0 {
		t.Fatalf("the log = %d lines, %+v, %v, want 3 signed entries", len(lines), report, err)
	}
	changed := bytes.Replace(lines[2], []byte(`"wiki"`), []byte(`"crm"`), 1)
	valid, err := client.CheckLog(ctx, [][]byte{lines[0], changed, []byte("{}")})
	if err != nil || len(valid) != 3 || !valid[0] || valid[1] || valid[2] {
		t.Fatalf("CheckLog() = %v, %v, want valid, changed, malformed", valid, err)
	}
	invalid := entry
	invalid.Path = "elsewhere"
	if err := client.Log(ctx, invalid); err == nil {
		t.Fatal("Log() of invalid fields succeeded")
	}

	other := newTestVault(t)
	_, without := other.serve(t, ServerOptions{})
	if err := without.Log(ctx, entry); !errors.Is(err, ErrNoLog) {
		t.Fatalf("Log() to a process without a log = %v, want ErrNoLog", err)
	}
}

// Lines beyond one message go in several requests, and every answer stays with its line, also after a line
// too long to send, which is answered as not matching.
func TestCheckLogKeepsAnswersWithTheirLinesAcrossRequests(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{KeepLog: true, RetentionDays: 90})
	ctx := withTimeout(t)
	if err := client.Log(ctx, invokelog.Fields{Path: "cli", Operation: "bookstack.pages.list", Version: 1,
		Connection: "wiki", Effect: "read", Result: "success"}); err != nil {
		t.Fatalf("Log() = %v", err)
	}
	files, _ := filepath.Glob(filepath.Join(tv.vault.Dir(), "logs", "*.jsonl"))
	if len(files) != 1 {
		t.Fatalf("log files = %v, want one", files)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	signed := bytes.TrimRight(data, "\n")
	changed := bytes.Replace(signed, []byte(`"wiki"`), []byte(`"crm"`), 1)

	var lines [][]byte
	var want []bool
	for size := 0; size <= 3*maxLogCheckBatch; size += len(signed) {
		if len(lines) == maxLogCheckBatch/len(signed)/2 {
			lines, want = append(lines, bytes.Repeat([]byte("x"), maxLogCheckBatch+1)), append(want, false)
		}
		// The parity of the index bits never repeats, so answers shifted by any number of lines differ.
		if bits.OnesCount(uint(len(lines)))%2 == 0 {
			lines, want = append(lines, signed), append(want, true)
		} else {
			lines, want = append(lines, changed), append(want, false)
		}
	}
	valid, err := client.CheckLog(ctx, lines)
	if err != nil || !slices.Equal(valid, want) {
		t.Fatalf("CheckLog() of %d lines = %v, %v, want %v", len(lines), valid, err, want)
	}
}

// A process that approves with agent tokens tells the vault's names; one that does not refuses both.
func TestServerTellsNamesOnlyWithTheVaultDirectory(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{Tokens: true})
	ctx := withTimeout(t)
	names, err := client.Names(ctx)
	if err != nil {
		t.Fatalf("Names() = %v", err)
	}
	if _, ok := names.Entries["wiki"]; !ok {
		t.Fatalf("Names() = %+v, want the entry wiki", names)
	}
	if _, _, err := client.ApproveWithToken(ctx, "not-a-token", nil, nil, nil, nil); !errors.Is(err, vault.ErrTokenUnknown) {
		t.Fatalf("ApproveWithToken() of an unknown token = %v, want ErrTokenUnknown", err)
	}

	other := newTestVault(t)
	_, without := other.serve(t, ServerOptions{})
	if _, err := without.Names(ctx); !errors.Is(err, ErrNoNames) {
		t.Fatalf("Names() = %v, want ErrNoNames", err)
	}
	if _, _, err := without.ApproveWithToken(ctx, "x", nil, nil, nil, nil); !errors.Is(err, ErrNoTokens) {
		t.Fatalf("ApproveWithToken() = %v, want ErrNoTokens", err)
	}
}

// The process decides on the tools that need listing as the vault itself does.
func TestServerCoversNoToolTheModelDoesNotOffer(t *testing.T) {
	const listed = "bookstack.audit-log.list"
	tv := newTestVault(t)
	naming := tv.scope
	naming.Connection, naming.Tools = "naming", []string{listed}
	if err := tv.vault.Approve([]vault.Scope{naming}); err != nil {
		t.Fatal(err)
	}
	tokens := map[string]string{}
	for _, model := range []string{"wiki", "naming"} {
		token, err := tv.vault.CreateToken(model, []string{model}, nil)
		if err != nil {
			t.Fatal(err)
		}
		tokens[model] = token.Value
	}
	_, client := tv.serve(t, ServerOptions{Tokens: true})
	for _, tc := range []struct {
		name, model, tool string
		approved          bool
	}{
		{"unnamed", "wiki", listed, false},
		{"without-it", "wiki", "bookstack.pages.list", true},
		{"named", "naming", listed, true},
	} {
		change := tv.scope
		change.Connection, change.Tools = tc.name, []string{tc.tool}
		result, _, err := client.ApproveWithToken(withTimeout(t), tokens[tc.model], []vault.Scope{tv.scope, naming, change},
			nil, []string{listed}, []string{tc.name})
		if err != nil || len(result.Changes) != 1 || result.Changes[0].Approved != tc.approved {
			t.Errorf("%s: ApproveWithToken() = %+v, %v, want approved %v", tc.name, result, err, tc.approved)
		}
	}
}

// The process takes its idle time, maximum and log retention from settings.age, read with its own key, and
// from nothing else; an untrusted settings.age gives the defaults and never truncates the log.
func TestProcessSettingsComeFromSettingsAge(t *testing.T) {
	tv := newTestVault(t)
	if idle, maxUnlock, retention := processSettings(tv.vault.Dir(), tv.key); idle != vault.DefaultSettings().IdleTimeout ||
		maxUnlock != 0 || retention != vault.DefaultRetentionDays {
		t.Fatalf("processSettings() without settings.age = %v, %v, %d", idle, maxUnlock, retention)
	}
	settings := vault.DefaultSettings()
	settings.IdleTimeout, settings.MaxUnlock, settings.RetentionDays = time.Hour, 2*time.Hour, 7
	if err := tv.vault.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tv.dir, "config.yaml"), []byte("logs:\n  retention_days: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if idle, maxUnlock, retention := processSettings(tv.vault.Dir(), tv.key); idle != time.Hour ||
		maxUnlock != 2*time.Hour || retention != 7 {
		t.Fatalf("processSettings() = %v, %v, %d, want settings.age's", idle, maxUnlock, retention)
	}
	if err := os.WriteFile(filepath.Join(tv.vault.Dir(), "settings.age"), []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if idle, maxUnlock, retention := processSettings(tv.vault.Dir(), tv.key); idle != DefaultIdleTimeout ||
		maxUnlock != 0 || retention != 0 {
		t.Fatalf("processSettings() with an untrusted settings.age = %v, %v, %d", idle, maxUnlock, retention)
	}
}

// Every outcome of a handover is logged as before the kit, as one signed entry or none: the archive over the
// limit, before the release verified, as release-unverified, the installed program over it, after, as
// program-mismatch, and nothing for a handover the update setting declined or one refused because another
// was under way.
func TestHandoverOutcomesAreLoggedAsBefore(t *testing.T) {
	tv := newTestVault(t)
	for _, tc := range []struct {
		result   kitvaultproc.HandoverResult
		verified bool
		want     string
	}{
		{kitvaultproc.HandoverResult{HandedOver: true}, true, "success"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverNotVerified}, false, "release-unverified"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverTooLarge}, false, "release-unverified"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverOlder}, true, "release-older"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverTooLarge}, true, "program-mismatch"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverProgramUnchanged}, true, "program-unchanged"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverProgramMismatch}, true, "program-mismatch"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverNoSuccessor}, true, "handover-failed"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverUnsupported}, false, "handover-failed"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverRollback}, false, "handover-failed"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverAnswerUnreadable}, true, "handover-failed"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverNotReplaced}, true, "handover-failed"},
		{kitvaultproc.HandoverResult{}, true, "handover-failed"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverBadRequest}, false, "bad-request"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverLocked}, true, "locked"},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverDeclined}, true, ""},
		{kitvaultproc.HandoverResult{Reason: kitvaultproc.HandoverBusy}, false, ""},
	} {
		dir := t.TempDir()
		p := newProcess(tv.key, processOptions{vaultDir: dir, keepLog: true, update: true})
		p.verified = tc.verified
		_ = p.onHandover(nil, tc.result)
		var want []string
		if tc.want != "" {
			want = []string{tc.want}
		}
		if got := handoverLog(t, dir); !slices.Equal(got, want) {
			t.Errorf("onHandover(%+v) after verified %v logged %q, want %q", tc.result, tc.verified, got, want)
		}
	}
}

// handoverLog is the result of every handover entry in the invocation log of the vault in dir, each of which
// must be signed.
func handoverLog(t *testing.T, dir string) []string {
	t.Helper()
	var results []string
	for _, line := range strings.Split(strings.TrimSpace(logText(t, dir)), "\n") {
		var entry struct {
			invokelog.Entry
			MAC string `json:"mac"`
		}
		if line == "" || json.Unmarshal([]byte(line), &entry) != nil || entry.Operation != invokelog.OperationHandover {
			continue
		}
		if entry.MAC == "" {
			t.Errorf("the handover entry %s is not signed", line)
		}
		results = append(results, entry.Result)
	}
	return results
}

// A replaced program locks the process at the next refused client, not on the kit's watch, and only that
// lock is logged as program-replaced.
func TestReplacedProgramLocksAndLogsOnARefusedClient(t *testing.T) {
	tv := newTestVault(t)
	p := newProcess(tv.key, processOptions{vaultDir: tv.vault.Dir(), keepLog: true})
	if cfg := p.config(limits{idleTimeout: time.Hour}); cfg.ReplacedProgram != kitvaultproc.ReplacedLocksOnClient {
		t.Fatalf("Config.ReplacedProgram = %v, want ReplacedLocksOnClient", cfg.ReplacedProgram)
	}
	_ = p.onLock(nil, kitvaultproc.LockEvent{Reason: kitvaultproc.LockProgramReplaced, Trigger: kitvaultproc.TriggerWatch})
	_ = p.onLock(nil, kitvaultproc.LockEvent{Reason: kitvaultproc.LockIdle})
	if log := logText(t, tv.vault.Dir()); log != "" {
		t.Fatalf("the log = %s, want nothing for a lock no refused client caused", log)
	}
	p = newProcess(tv.key, processOptions{vaultDir: tv.vault.Dir(), keepLog: true})
	_ = p.onLock(nil, kitvaultproc.LockEvent{Reason: kitvaultproc.LockProgramReplaced,
		Trigger: kitvaultproc.TriggerRefusedClient})
	if log := logText(t, tv.vault.Dir()); !strings.Contains(log, `"result":"program-replaced"`) {
		t.Fatalf("the log = %s, want the lock logged as program-replaced", log)
	}
}

// The process signs an entry of a tool request with its tool.
func TestServerLogsTheToolOfARequestEntry(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{KeepLog: true, RetentionDays: 90})
	ctx := withTimeout(t)
	entry := invokelog.Fields{Path: "tui", Operation: invokelog.OperationRequestBlock, Connection: "wiki",
		Tool: "wiki.pages.delete", Effect: "update", Result: "success"}
	if err := client.Log(ctx, entry); err != nil {
		t.Fatalf("Log(tool request) = %v", err)
	}
	report, err := invokelog.VerifyWith(tv.vault.Dir(), client.LogChecker(ctx))
	if err != nil || report.Broken || !report.Checked || report.Days[0].Unverified != 0 || report.Days[0].Entries != 1 {
		t.Fatalf("VerifyWith(process) = %+v, %v, want 1 checked, signed entry", report, err)
	}
	if log := logText(t, tv.vault.Dir()); !strings.Contains(log, `"tool":"wiki.pages.delete"`) {
		t.Fatalf("the tool request entry lacks its tool: %s", log)
	}
}

// A forward credential reaches only the connection whose approval releases it, and only the fields it names.
func TestServerUsesAForwardCredentialForTheReleasingConnection(t *testing.T) {
	tv := newTestVault(t)
	forward := func() vault.Scope {
		s := tv.scope
		s.Forward = []vault.ForwardSecret{{Name: "shared", Fields: []string{"user", "pass"}}}
		return s
	}
	for role, value := range map[string]string{"user": "synthetic-user", "pass": "synthetic-pass", "key": "synthetic-key"} {
		done(t, tv.vault.Set("shared", role, value, nil))
	}
	done(t, tv.vault.Approve([]vault.Scope{forward()}))
	_, client := tv.serve(t, ServerOptions{})
	ctx := withTimeout(t)

	if value, found, err := usedSecret(t, client, "shared", "user", forward()); err != nil || !found || value != "synthetic-user" {
		t.Fatalf("the secret of a released forward credential = %q, %v, %v, want its value", value, found, err)
	}
	if err := client.CheckCredential(ctx, forward(), "shared"); err != nil {
		t.Errorf("CheckCredential() of a released forward credential = %v", err)
	}
	if value, _, err := usedSecret(t, client, "shared", "key", forward()); !errors.Is(err, vault.ErrApprovalRequired) || value != "" {
		t.Errorf("the secret of a field outside the release = %q, %v, want ErrApprovalRequired", value, err)
	}
	other := forward()
	other.Connection, other.Forward = "wiki2", nil
	more := forward()
	more.Forward = append(more.Forward, vault.ForwardSecret{Name: "wiki", Fields: []string{"token"}})
	changed := forward()
	changed.Forward[0].Fields = []string{"user", "pass", "key"}
	for name, scope := range map[string]vault.Scope{"a connection that does not release it": other,
		"the approved connection without the release": tv.scope, "a scope that releases more": more,
		"a changed field list": changed} {
		if value, _, err := usedSecret(t, client, "shared", "user", scope); !errors.Is(err, vault.ErrApprovalRequired) || value != "" {
			t.Errorf("the secret for %s = %q, %v, want ErrApprovalRequired", name, value, err)
		}
		if err := client.CheckCredential(ctx, scope, "shared"); !errors.Is(err, vault.ErrApprovalRequired) {
			t.Errorf("CheckCredential() for %s = %v, want ErrApprovalRequired", name, err)
		}
	}
	if value, found, err := usedSecret(t, client, "unlisted", "user", forward()); err != nil || found || value != "" {
		t.Errorf("the secret of a credential not held = %q, %v, %v", value, found, err)
	}
}

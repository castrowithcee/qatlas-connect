package vault

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// legacyFixture is a vault written by the build that still used the former labels. Its secrets are synthetic
// canaries.
type legacyFixture struct {
	Passphrase string `json:"passphrase"`
	Token      string `json:"agent_token"`
	Scope      Scope  `json:"scope"`
}

// copyLegacyVault copies testdata/legacy-v1/<mode> into a fresh temp home and returns the vault on it.
func copyLegacyVault(t *testing.T, mode string) (*Vault, legacyFixture) {
	t.Helper()
	lowWorkFactor(t)
	var meta legacyFixture
	raw, err := os.ReadFile(filepath.Join("testdata", "legacy-v1", "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}
	v := New(t.TempDir())
	if err := os.MkdirAll(v.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join("testdata", "legacy-v1", mode)
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(v.Dir(), e.Name()), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return v, meta
}

func unlockLegacy(t *testing.T) (*Vault, legacyFixture) {
	t.Helper()
	v, meta := copyLegacyVault(t, "encrypted")
	if _, err := v.Unlock(meta.Passphrase); err != nil {
		t.Fatalf("Unlock() = %v", err)
	}
	return v, meta
}

func rawSettings(t *testing.T, v *Vault) settingsDocument {
	t.Helper()
	plain := readSealed(t, v, settingsFile)
	var doc settingsDocument
	if err := json.Unmarshal(plain, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func rawTokens(t *testing.T, v *Vault) tokenDocument {
	t.Helper()
	plain := readSealed(t, v, tokensFile)
	var doc tokenDocument
	if err := json.Unmarshal(plain, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func writeSettingsDoc(t *testing.T, v *Vault, doc settingsDocument) {
	t.Helper()
	plain, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	writeSealed(t, v, settingsFile, plain)
}

func writeTokenDoc(t *testing.T, v *Vault, doc tokenDocument) {
	t.Helper()
	plain, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	writeSealed(t, v, tokensFile, plain)
}

// wantRelabelled fails unless the settings and the token of the fixture read, and both files hold a check value
// of the vault's own key under the current label.
func wantRelabelled(t *testing.T, v *Vault, meta legacyFixture) {
	t.Helper()
	key := testKey(t, v)
	if s, err := v.Settings(); err != nil || s.IdleTimeout != 7*time.Hour || s.RetentionDays != 33 || s.Update != UpdateLock {
		t.Fatalf("Settings() = %+v, %v, want those of the fixture", s, err)
	}
	tokens, err := v.Tokens()
	if err != nil || len(tokens) != 1 || tokens[0].Value != meta.Token {
		t.Fatalf("Tokens() = %d tokens, %v, want the one of the fixture", len(tokens), err)
	}
	settings, held := rawSettings(t, v), rawTokens(t, v)
	if mac, err := settingsMACWith(key, settings, settingsMACLabel); err != nil || mac != settings.MAC {
		t.Errorf("settings.age is not under the current label and key: %v", err)
	}
	if mac, err := tokenMACWith(key, held.Tokens, tokenMACLabel); err != nil || mac != held.MAC {
		t.Errorf("tokens.age is not under the current label and key: %v", err)
	}
}

// wantUntrusted fails unless the settings read as the safe ones and no token is used, both with their error.
func wantUntrusted(t *testing.T, v *Vault, when string) {
	t.Helper()
	if s, err := v.Settings(); !errors.Is(err, ErrSettingsUntrusted) || s != SafeSettings() {
		t.Errorf("%s: Settings() = %+v, %v, want the safe ones and ErrSettingsUntrusted", when, s, err)
	}
	if tokens, err := v.Tokens(); !errors.Is(err, ErrTokensTampered) || tokens != nil {
		t.Errorf("%s: Tokens() = %d, %v, want ErrTokensTampered", when, len(tokens), err)
	}
}

// putFormerLabels writes both files of v, moved to a hybrid key, the way a release after the rename left them
// that moved the vault without changing either: under the former label and the key from before the move.
func putFormerLabels(t *testing.T, v *Vault) {
	t.Helper()
	earlier := testKey(t, v).Previous()
	if earlier == nil {
		t.Fatal("the vault has not moved")
	}
	settings, tokens := rawSettings(t, v), rawTokens(t, v)
	var err error
	if settings.MAC, err = settingsMACWith(earlier, settings, formerSettingsMACLabel); err != nil {
		t.Fatal(err)
	}
	if tokens.MAC, err = tokenMACWith(earlier, tokens.Tokens, formerTokenMACLabel); err != nil {
		t.Fatal(err)
	}
	writeSettingsDoc(t, v, settings)
	writeTokenDoc(t, v, tokens)
}

// The first unlock keeps the settings and the agent tokens of a vault under the former labels and writes both
// under the current ones; the next unlock writes nothing.
func TestUnlockRelabelsOnce(t *testing.T) {
	v, meta := unlockLegacy(t)
	if value, found, _, err := v.Get("gh-a", "token", nil); err != nil || !found || value != "canary-secret-a" {
		t.Fatalf("Get() = found %v, err %v", found, err)
	}
	wantRelabelled(t, v, meta)
	before := filesOf(t, v.Dir())
	wantRelabelled(t, unlocked(t, v, meta.Passphrase), meta)
	if !sameFiles(before, filesOf(t, v.Dir())) {
		t.Error("the next unlock wrote again")
	}
}

// A vault that moved to a hybrid key and still carries the former labels, as release v3.11.0 leaves one whose
// settings and tokens nobody changed, is relabelled by an unlock and by a process that holds the key alone.
// Without that, nothing accepts the former labels.
func TestMovedVaultWithFormerLabelsIsRelabelled(t *testing.T) {
	v, meta := unlockLegacy(t)
	putFormerLabels(t, v)
	wantUntrusted(t, v, "under the former labels")
	wantRelabelled(t, unlocked(t, v, meta.Passphrase), meta)

	putFormerLabels(t, v)
	process, err := OpenWithKey(v.Dir(), testKey(t, v))
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Relabel(); err != nil {
		t.Fatal(err)
	}
	wantRelabelled(t, process, meta)
}

// A vault process that still holds the key from before the move relabels with it, and the unlock that moves
// the vault afterwards keeps the settings and the tokens.
func TestRelabelBeforeTheMove(t *testing.T) {
	v, meta := copyLegacyVault(t, "encrypted")
	process, err := OpenWithKey(v.Dir(), earlierKey(t, v, meta.Passphrase))
	if err != nil {
		t.Fatal(err)
	}
	wantUntrusted(t, process, "before relabelling")
	if err := process.Relabel(); err != nil {
		t.Fatal(err)
	}
	wantRelabelled(t, process, meta)
	person := unlocked(t, v, meta.Passphrase)
	if s, err := person.Settings(); err != nil || s.IdleTimeout != 7*time.Hour {
		t.Errorf("Settings() after the move = %+v, %v", s, err)
	}
	if tokens, err := person.Tokens(); err != nil || len(tokens) != 1 || tokens[0].Value != meta.Token {
		t.Errorf("Tokens() after the move = %d, %v", len(tokens), err)
	}
}

// Files that cannot be written anew leave the vault open with the safe settings and no token, both reported,
// and the next unlock relabels them.
func TestRelabelThatFailsIsReportedAndTriedAgain(t *testing.T) {
	v, meta := copyLegacyVault(t, "encrypted")
	blocker := filepath.Join(v.Dir(), approvalsChangeLockFile)
	if err := os.Mkdir(blocker, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Unlock(meta.Passphrase); err != nil {
		t.Fatal(err)
	}
	wantUntrusted(t, v, "with the lock blocked")
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	wantRelabelled(t, unlocked(t, v, meta.Passphrase), meta)
}

// A settings.age of the first schema stays one, so the settings it lacks are still taken over by a person.
func TestRelabelKeepsTheFirstSettingsSchema(t *testing.T) {
	v, meta := unlockLegacy(t)
	doc := settingsDocument{Schema: 1, UpdateHandover: string(UpdateLock)}
	var err error
	if doc.MAC, err = settingsMACWith(testKey(t, v).Previous(), doc, formerSettingsMACLabel); err != nil {
		t.Fatal(err)
	}
	writeSettingsDoc(t, v, doc)
	next := unlocked(t, v, meta.Passphrase)
	if s, err := next.Settings(); err != nil || s.Update != UpdateLock {
		t.Fatalf("Settings() = %+v, %v", s, err)
	}
	if current, err := next.SettingsCurrent(); err != nil || current || rawSettings(t, next).Schema != 1 {
		t.Errorf("SettingsCurrent() = %v, %v, want a file of the first schema", current, err)
	}
}

// Relabelling takes no check value but the vault's own under the former label of the very file: any other one,
// and content changed after it was computed, stays as it is and untrusted.
func TestRelabelLeavesForeignAndTamperedFilesUntrusted(t *testing.T) {
	v, meta := unlockLegacy(t)
	settings, tokens := rawSettings(t, v), rawTokens(t, v)
	foreign, _ := copyLegacyVault(t, "encrypted")
	if err := os.RemoveAll(foreign.Dir()); err != nil {
		t.Fatal(err)
	}
	if err := foreign.Set("x", "token", "x", offering("s3cret-phrase")); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		key                       *kitvault.Key
		settingsLabel, tokenLabel string
		changed                   bool
	}{
		"labels swapped":     {testKey(t, v), formerTokenMACLabel, formerSettingsMACLabel, false},
		"fingerprint labels": {testKey(t, v), fingerprintLabel, legacyFingerprintLabel, false},
		"unknown labels":     {testKey(t, v), "qatlas vault settings v0", "qatlas agent tokens v0", false},
		"another vault":      {testKey(t, foreign), formerSettingsMACLabel, formerTokenMACLabel, false},
		"changed content":    {testKey(t, v), formerSettingsMACLabel, formerTokenMACLabel, true},
	} {
		s, k := settings, tokens
		s.MAC, _ = settingsMACWith(c.key, s, c.settingsLabel)
		k.MAC, _ = tokenMACWith(c.key, k.Tokens, c.tokenLabel)
		if c.changed {
			s.IdleTimeoutNS++
			k.Tokens = append([]Token(nil), k.Tokens...)
			k.Tokens[0].Models = []string{"other"}
		}
		writeSettingsDoc(t, v, s)
		writeTokenDoc(t, v, k)
		before := filesOf(t, v.Dir())
		wantUntrusted(t, unlocked(t, v, meta.Passphrase), name)
		if !sameFiles(before, filesOf(t, v.Dir())) {
			t.Errorf("%s: the unlock changed the files", name)
		}
	}
}

// A fingerprint holds under the current label only, never for a changed scope or under another label.
func TestFingerprintMatches(t *testing.T) {
	scope := vorbildScope("")
	current := Fingerprint(scope, "id1")
	if !FingerprintMatches(current, scope, "id1") {
		t.Fatal("the current fingerprint must match")
	}
	changed := scope
	changed.Targets = []string{"repos/o/other"}
	if FingerprintMatches(current, changed, "id1") || FingerprintMatches(current, scope, "id2") {
		t.Error("the fingerprint matched a changed scope or entry")
	}
	for name, stored := range map[string]string{"former label": fingerprintWith(legacyFingerprintLabel, scope, "id1"),
		"foreign label": fingerprintWith(tokenMACLabel, scope, "id1"), "empty": ""} {
		if FingerprintMatches(stored, scope, "id1") {
			t.Errorf("%s: the fingerprint matched", name)
		}
	}
}

package cli

import (
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

// A changed address is shown and asked about before anything is written; without a yes, and without an
// answer at all, the connection stays open while the others are approved.
func TestVaultApproveAsksForAChangedAddress(t *testing.T) {
	for name, tt := range map[string]struct {
		answer   bool
		err      error
		approved bool
	}{
		"yes":       {answer: true, approved: true},
		"no":        {},
		"no answer": {answer: true, err: vault.ErrNoTerminal},
	} {
		t.Run(name, func(t *testing.T) {
			dir := twoConnectionVaultFixture(t)
			v := seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, "s3cret-phrase")
			approveConnections(t, dir, v)
			data, err := os.ReadFile(configIn(dir))
			if err != nil {
				t.Fatal(err)
			}
			old := loadConfig(t, dir).Services["wiki"].BaseURL
			moved := strings.ReplaceAll(string(data), old, "https://moved.example.test")
			if moved == string(data) {
				t.Fatal("the move did not apply")
			}
			if err := os.WriteFile(configIn(dir), []byte(moved), 0o600); err != nil {
				t.Fatal(err)
			}
			var asked []string
			withVaultConfirm(t, func(question string) (bool, error) {
				asked = append(asked, question)
				return tt.answer && !errors.Is(tt.err, vault.ErrNoTerminal), tt.err
			})
			withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
			code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "approve", "--config", configIn(dir))
			if code != exitOK || len(asked) == 0 || !strings.Contains(asked[0], "https://moved.example.test") ||
				!strings.Contains(asked[0], old) {
				t.Fatalf("exit %d, asked %q, stdout %q, stderr %q", code, asked, stdout, stderr)
			}
			if open := openChanges(t, dir); (len(open) == 0) != tt.approved {
				t.Errorf("open = %v, stdout %q, want approved %v", open, stdout, tt.approved)
			}
			if !tt.approved && !strings.Contains(stdout, "stays open: "+newAddressReason) {
				t.Errorf("stdout = %q, want the reason", stdout)
			}
		})
	}
}

// Encrypting and approving everything leave a connection open whose extra certificate cannot be checked.
func TestVaultEncryptAndApproveLeaveUncheckedCertificatesOpen(t *testing.T) {
	dir := twoConnectionVaultFixture(t)
	data, err := os.ReadFile(configIn(dir))
	if err != nil {
		t.Fatal(err)
	}
	seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, "s3cret-phrase")
	moved := strings.ReplaceAll(string(data), loadConfig(t, dir).Services["wiki"].BaseURL, "https://203.0.113.7")
	if err := os.WriteFile(configIn(dir), []byte(moved), 0o600); err != nil {
		t.Fatal(err)
	}
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	certs := certificatePEM(t)
	code, stdout, stderr := runWithInput(t, &Options{}, certs, "config", "certificates", "set", "wiki", "-",
		"--config", configIn(dir))
	if code != exitOK {
		t.Fatalf("set: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = runWithInput(t, &Options{}, "", "vault", "approve", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stdout, "wiki stays open (203.0.113.7): the address is not only in your own network") ||
		strings.Contains(stdout, "approved ") {
		t.Errorf("approve: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// Encrypting names what it could not check and approves only the rest.
func TestVaultEncryptLeavesUncheckedCertificatesOpen(t *testing.T) {
	dir := twoConnectionVaultFixture(t)
	if err := vault.New(vaulttest.Unencrypted(t, dir)).Set("wiki-vault", "token-id", canaryVault, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(configIn(dir))
	if err != nil {
		t.Fatal(err)
	}
	moved := strings.ReplaceAll(string(data), loadConfig(t, dir).Services["wiki"].BaseURL, "https://203.0.113.7")
	if err := os.WriteFile(configIn(dir), []byte(moved), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := runWithInput(t, &Options{}, certificatePEM(t), "config", "certificates", "set", "wiki",
		"-", "--config", configIn(dir)); code != exitOK {
		t.Fatalf("set: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	withVaultPassphrase(t, sequencedPassphrases("s3cret-phrase", "s3cret-phrase"))
	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "encrypt", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stdout, "the vault is encrypted\nwiki") ||
		!strings.Contains(stdout, "stays open (203.0.113.7)") || strings.Contains(stdout, "approved ") {
		t.Errorf("encrypt: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// answerEveryApproval gives the passphrase and a yes to every changed address, whose question masks it.
func answerEveryApproval(t *testing.T) {
	t.Helper()
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	withVaultConfirm(t, func(question string) (bool, error) {
		for _, canary := range []string{canaryApprovalUser, canaryApprovalPass, canaryApprovalPass2, canaryApprovalQuery} {
			if strings.Contains(question, canary) {
				t.Errorf("question shows %q: %s", canary, question)
			}
		}
		return true, nil
	})
}

// writeVaultConfig replaces the configuration of dir with the two connection fixture, edited by the pairs of
// old and new text.
func writeVaultConfig(t *testing.T, dir string, pairs ...string) {
	t.Helper()
	body := twoConnectionVaultConfig
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(body, pairs[i]) {
			t.Fatalf("the fixture lacks %q", pairs[i])
		}
		body = strings.Replace(body, pairs[i], pairs[i+1], 1)
	}
	if err := os.WriteFile(configIn(dir), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A connection that names no changed field, because it is new or renamed, is asked about when its secret was
// approved for other addresses only, the approval of the connection it replaces included.
func TestVaultApproveAsksForTheAddressOfANewConnection(t *testing.T) {
	const other = "https://other.example.invalid"
	services := []string{"credentials:", "  other:\n    provider: bookstack\n    base_url: " + other + "\ncredentials:"}
	added := []string{"defaults:", "  wiki3:\n    service: other\n    credential: wiki-vault\ndefaults:"}
	moved := []string{"wiki2:\n    service: wiki", "wiki3:\n    service: other"}
	for name, tt := range map[string]struct {
		edit []string
		asks bool
	}{
		"new with a stored credential": {append(append([]string{}, services...), added...), true},
		"renamed and moved":            {append(append([]string{}, services...), moved...), true},
		"renamed only":                 {[]string{"wiki2:", "wiki3:"}, false},
	} {
		for _, format := range []string{"table", "json"} {
			t.Run(name+" "+format, func(t *testing.T) {
				dir := twoConnectionVaultFixture(t)
				v := seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, "s3cret-phrase")
				approveConnections(t, dir, v)
				writeVaultConfig(t, dir, tt.edit...)
				var asked []string
				withVaultConfirm(t, func(question string) (bool, error) {
					asked = append(asked, question)
					return false, nil
				})
				withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
				code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "approve", "--output", format,
					"--config", configIn(dir))
				if code != exitOK {
					t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
				}
				_, open := openChanges(t, dir)["wiki3"]
				report := pendingNames(t, dir)
				if !tt.asks {
					if len(asked) != 0 || open || len(report) != 0 {
						t.Fatalf("asked %q, open %v, want approved without a question", asked, report)
					}
					return
				}
				if len(asked) != 1 || !strings.Contains(asked[0], "wiki3") || !strings.Contains(asked[0], other) ||
					!slices.Equal(report, []string{"wiki3"}) {
					t.Fatalf("asked %q, open %v, want wiki3 asked and left open", asked, report)
				}
				want := []string{"  address  " + other, "wiki3 stays open: " + newAddressReason}
				if format == "json" {
					want = []string{`"address":"` + other + `"`, `"left_open":[{"connection":"wiki3"`}
				}
				for _, text := range want {
					if !strings.Contains(stdout, text) {
						t.Errorf("stdout lacks %q:\n%s", text, stdout)
					}
				}
			})
		}
	}
}

func pendingNames(t *testing.T, dir string) []string {
	t.Helper()
	v := vault.New(dir)
	if _, err := v.Unlock("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	report, err := approval.Pending(loadConfig(t, dir), v)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, change := range report.Open {
		names = append(names, change.Connection)
	}
	return names
}

func setCertificates(t *testing.T, dir, service, certificates string) {
	t.Helper()
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	code, stdout, stderr := runWithInput(t, &Options{}, certificates, "config", "certificates", "set", service, "-",
		"--config", configIn(dir))
	if code != exitOK {
		t.Fatalf("set: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// An address of the configuration never brings control or direction characters to the terminal.
func TestVaultApproveDefusesTheAddress(t *testing.T) {
	dir := twoConnectionVaultFixture(t)
	v := seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, "s3cret-phrase")
	approveConnections(t, dir, v)
	writeVaultConfig(t, dir, "https://wiki.example.invalid", "http://a%c2%9b31mred%e2%80%ae.invalid")
	setCertificates(t, dir, "wiki", certificatePEM(t))
	var shown []string
	withVaultConfirm(t, func(question string) (bool, error) {
		shown = append(shown, question)
		return false, nil
	})
	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "approve", "--config", configIn(dir))
	shown = append(shown, stdout, stderr)
	if code != exitOK || !strings.Contains(stdout, "the address uses http, so no certificate is checked at all") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	for _, text := range shown {
		if strings.ContainsAny(text, "\u009b\u202e") {
			t.Errorf("output holds a control or direction character: %q", text)
		}
	}
}

// Both commands name the address whose certificate passed, and the JSON output names what stays open.
func TestVaultNamesCheckedAndOpenCertificates(t *testing.T) {
	device := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(device.Close)
	certificates := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: device.Certificate().Raw}))
	edit := []string{"https://wiki.example.invalid", device.URL,
		"credentials:", "  public:\n    provider: bookstack\n    base_url: https://203.0.113.7\ncredentials:",
		"wiki2:\n    service: wiki", "wiki2:\n    service: public"}
	for _, command := range []string{"encrypt", "approve"} {
		t.Run(command, func(t *testing.T) {
			dir := twoConnectionVaultFixture(t)
			args := []string{"vault", command, "--config", configIn(dir)}
			if command == "encrypt" {
				if err := vault.New(vaulttest.Unencrypted(t, dir)).Set("wiki-vault", "token-id", canaryVault, nil); err != nil {
					t.Fatal(err)
				}
			} else {
				seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, "s3cret-phrase")
				args = append(args, "--output", "json")
			}
			writeVaultConfig(t, dir, edit...)
			setCertificates(t, dir, "wiki", certificates)
			setCertificates(t, dir, "public", certificates)
			withVaultPassphrase(t, sequencedPassphrases("s3cret-phrase", "s3cret-phrase"))
			// Encrypting asks nothing; approving asks about the address whose certificate passed, and no other.
			var asked []string
			withVaultConfirm(t, func(question string) (bool, error) {
				asked = append(asked, question)
				return true, nil
			})
			code, stdout, stderr := runWithInput(t, &Options{}, "", args...)
			if (command == "approve") != (len(asked) == 1 && strings.Contains(asked[0], device.URL+" for wiki?")) ||
				len(asked) > 1 {
				t.Errorf("asked %q", asked)
			}
			want := []string{"checked the certificate at " + strings.TrimPrefix(device.URL, "https://"),
				"approved 1 connection to read from it: wiki"}
			if command == "approve" {
				want = []string{`"approved":["wiki"]`, `"left_open":[{"connection":"wiki2","reason":"the address is not`}
			}
			for _, text := range want {
				if code != exitOK || !strings.Contains(stdout, text) {
					t.Errorf("exit %d, stderr %q, stdout lacks %q:\n%s", code, stderr, text, stdout)
				}
			}
			if names := pendingNames(t, dir); !slices.Equal(names, []string{"wiki2"}) {
				t.Errorf("open = %v, want wiki2 alone", names)
			}
		})
	}
}

// approveAnswering runs 'vault approve' with answer to every question and returns the questions.
func approveAnswering(t *testing.T, dir string, answer bool) (asked []string, stdout string) {
	t.Helper()
	withVaultConfirm(t, func(question string) (bool, error) {
		asked = append(asked, question)
		return answer, nil
	})
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "approve", "--config", configIn(dir))
	if code != exitOK {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	return asked, stdout
}

// Whatever takes the earlier approvals away from a secret, moving it is asked about: a credential and its
// connection renamed by hand, lost approvals, and approvals an earlier run removed as stale.
func TestVaultApproveAsksWhereNoApprovalIsLeft(t *testing.T) {
	const moved = "https://moved.example.invalid"
	move := []string{"https://wiki.example.invalid", moved}
	for name, prepare := range map[string]func(t *testing.T, dir string){
		"credential and connections renamed by hand": func(t *testing.T, dir string) {
			writeVaultConfig(t, dir, append([]string{"wiki-vault:", "renamed-vault:", "credential: wiki-vault",
				"credential: renamed-vault", "credential: wiki-vault", "credential: renamed-vault",
				"  wiki:\n    service", "  wiki3:\n    service", "wiki2:", "wiki4:", "knowledge: wiki", "knowledge: wiki3"},
				move...)...)
			answerEveryApproval(t)
			code, stdout, stderr := runWithInput(t, &Options{}, "", "config", "rename", "credential", "wiki-vault",
				"renamed-vault", "--adopt", "--config", configIn(dir))
			if code != exitOK {
				t.Fatalf("adopt: exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
		},
		"approvals deleted": func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, vault.DirName, "approvals.age")); err != nil {
				t.Fatal(err)
			}
			writeVaultConfig(t, dir, move...)
		},
		"stale approvals removed before": func(t *testing.T, dir string) {
			if err := os.WriteFile(configIn(dir), []byte("version: 4\ncredentials:\n  wiki-vault:\n    type: vault\n"),
				0o600); err != nil {
				t.Fatal(err)
			}
			approveAnswering(t, dir, false)
			writeVaultConfig(t, dir, move...)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := twoConnectionVaultFixture(t)
			v := seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, "s3cret-phrase")
			approveConnections(t, dir, v)
			prepare(t, dir)
			asked, stdout := approveAnswering(t, dir, false)
			if len(asked) != 1 || !strings.Contains(asked[0], moved) || len(pendingNames(t, dir)) != 2 {
				t.Errorf("asked %q, open %v, stdout %q", asked, pendingNames(t, dir), stdout)
			}
		})
	}
}

// The first approval of a secret asks once per address, naming every connection to it, and one answer decides
// them all. Addresses that only read alike are asked apart.
func TestVaultApproveAsksOncePerAddress(t *testing.T) {
	withLogin := func(password string) string {
		u := url.URL{Scheme: "https", Host: "wiki.example.invalid", User: url.UserPassword("a", password)}
		return u.String()
	}
	for name, tt := range map[string]struct {
		edit      []string
		answer    bool
		questions int
		open      int
	}{
		"one address, no":  {nil, false, 1, 2},
		"one address, yes": {nil, true, 1, 0},
		"addresses that differ in a masked part": {[]string{"https://wiki.example.invalid",
			withLogin("one"), "credentials:",
			"  other:\n    provider: bookstack\n    base_url: " + withLogin("two") + "\ncredentials:",
			"wiki2:\n    service: wiki", "wiki2:\n    service: other"}, false, 2, 2},
	} {
		t.Run(name, func(t *testing.T) {
			dir := twoConnectionVaultFixture(t)
			seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, "s3cret-phrase")
			writeVaultConfig(t, dir, tt.edit...)
			asked, stdout := approveAnswering(t, dir, tt.answer)
			if len(asked) != tt.questions || len(pendingNames(t, dir)) != tt.open {
				t.Fatalf("asked %q, open %v, stdout %q", asked, pendingNames(t, dir), stdout)
			}
			if tt.questions == 1 && !strings.Contains(asked[0], "https://wiki.example.invalid for wiki, wiki2?") {
				t.Errorf("question = %q", asked[0])
			}
		})
	}
}

// answerAddressQuestion gives the passphrase and a yes to the one address question, which must hold want.
func answerAddressQuestion(t *testing.T, want string) {
	t.Helper()
	asked := 0
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	withVaultConfirm(t, func(question string) (bool, error) {
		if asked++; !strings.Contains(question, want) {
			t.Errorf("question = %q, want it to hold %q", question, want)
		}
		return true, nil
	})
	t.Cleanup(func() {
		if asked != 1 {
			t.Errorf("asked %d times, want once", asked)
		}
	})
}

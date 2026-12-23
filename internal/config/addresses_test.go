package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// mailCatalog knows a provider with an address to receive and an optional one to send, both instead of a base
// URL, one with a base URL and a further address, and one with a base URL alone.
type mailCatalog struct{}

func (mailCatalog) ProviderMetadata(id string) (ProviderMetadata, bool) {
	for _, m := range (mailCatalog{}).ProviderMetadataAll() {
		if m.ID == id {
			return m, true
		}
	}
	return ProviderMetadata{}, false
}

func (mailCatalog) ProviderMetadataAll() []ProviderMetadata {
	receive := AddressMetadata{Purpose: "receive", Label: "Server for receiving", LabelDE: "Server zum Empfangen",
		Help: "as your provider names it", HelpDE: "wie ihn dein Anbieter nennt",
		Forms: []AddressFormMetadata{{Form: AddressIMAPS}, {Form: AddressIMAPStartTLS, Port: 1143}}}
	send := receive
	send.Purpose, send.Optional = "send", true
	send.Forms = []AddressFormMetadata{{Form: AddressSMTPS}, {Form: AddressSMTPStartTLS}}
	feed := receive
	feed.Purpose, feed.Forms = "feed", []AddressFormMetadata{{Form: AddressHTTPS}}
	return []ProviderMetadata{{ID: "testmail", Name: "Test mail", Addresses: []AddressMetadata{receive, send}, NoBaseURL: true},
		{ID: "both", Name: "Both", Addresses: []AddressMetadata{feed}}, {ID: "plain", Name: "Plain"}}
}

func serviceYAML(body string) string {
	return "version: 4\nservices:\n    mail:\n        " + strings.ReplaceAll(body, "\n", "\n        ") + "\n"
}

func TestServiceAddressesAreValidated(t *testing.T) {
	const marker = "marker-value"
	receive := "provider: testmail\naddresses:\n    receive: "
	for name, tt := range map[string]struct{ body, code, field string }{
		"both":                  {receive + "imaps://a.example.test:993\n    send: smtp+starttls://b.example.test", "", ""},
		"optional one missing":  {receive + "imap+starttls://10.0.0.1", "", ""},
		"IPv6":                  {receive + "'imaps://[fd00::1]:993'", "", ""},
		"beside the base URL":   {"provider: both\nbase_url: https://a.example.test\naddresses:\n    feed: https://b.example.test/path", "", ""},
		"missing":               {"provider: testmail", CodeAddressMissing, "addresses.receive"},
		"missing beside a URL":  {"provider: both\nbase_url: https://a.example.test", CodeAddressMissing, "addresses.feed"},
		"empty":                 {receive + "''", CodeInvalidAddress, "addresses.receive"},
		"unencrypted":           {receive + "imap://" + marker + ".example.test:143", CodeInvalidAddress, "addresses.receive"},
		"http":                  {"provider: both\nbase_url: https://a.example.test\naddresses:\n    feed: http://" + marker + ".test", CodeInvalidAddress, "addresses.feed"},
		"form of another":       {receive + "smtps://" + marker + ".example.test:465", CodeInvalidAddress, "addresses.receive"},
		"no form":               {receive + marker + ".example.test:993", CodeInvalidAddress, "addresses.receive"},
		"credentials":           {receive + "imaps://user:" + marker + "@a.example.test:993", CodeInvalidAddress, "addresses.receive"},
		"credentials alone":     {receive + "user:" + marker + "@a.example.test", CodeInvalidAddress, "addresses.receive"},
		"query":                 {receive + "imaps://a.example.test:993?x=" + marker, CodeInvalidAddress, "addresses.receive"},
		"bare question mark":    {receive + "imaps://a.example.test:993?", CodeInvalidAddress, "addresses.receive"},
		"fragment":              {receive + "'imaps://a.example.test:993#" + marker + "'", CodeInvalidAddress, "addresses.receive"},
		"path":                  {receive + "imaps://a.example.test:993/" + marker, CodeInvalidAddress, "addresses.receive"},
		"port zero":             {receive + "imaps://" + marker + ":0", CodeInvalidAddress, "addresses.receive"},
		"port too high":         {receive + "imaps://" + marker + ":70000", CodeInvalidAddress, "addresses.receive"},
		"port missing":          {receive + "'imaps://" + marker + ":'", CodeInvalidAddress, "addresses.receive"},
		"port no number":        {receive + "imaps://a.example.test:" + marker, CodeInvalidAddress, "addresses.receive"},
		"no host":               {receive + "imaps://:993", CodeInvalidAddress, "addresses.receive"},
		"odd host":              {receive + "'imaps://" + marker + "%20x:993'", CodeInvalidAddress, "addresses.receive"},
		"address scope":         {receive + "'imaps://[fe80::1%25" + marker + "]:993'", CodeInvalidAddress, "addresses.receive"},
		"unknown purpose":       {receive + "imaps://a.example.test\n    " + marker + ": imaps://a.example.test", CodeUnknownAddress, "addresses"},
		"provider without them": {"provider: plain\nbase_url: https://a.example.test\naddresses:\n    " + marker + ": x", CodeAddressesUnsupported, "addresses"},
		"base URL beside":       {"provider: testmail\nbase_url: https://" + marker + ".test\naddresses:\n    receive: imaps://a.example.test", CodeInvalidBaseURL, "base_url"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := Decode(strings.NewReader(serviceYAML(tt.body)), mailCatalog{})
			if err != nil {
				t.Fatalf("Decode() = %v, want the entry kept as faulty at most", err)
			}
			err = cfg.Validate()
			problems := Problems(err)
			if tt.code == "" {
				if err != nil {
					t.Fatalf("Validate() = %v", err)
				}
				return
			}
			if len(problems) != 1 || problems[0].Code != tt.code || problems[0].Field != tt.field || problems[0].Hint() == "" {
				t.Fatalf("Validate() = %+v, want %s at %s", problems, tt.code, tt.field)
			}
			if strings.Contains(FaultText(problems), marker) {
				t.Errorf("%q quotes the value", FaultText(problems))
			}
		})
	}
}

// A document that does not decode never quotes an address, and one with a new fault is not saved.
func TestAddressErrorsQuoteNothing(t *testing.T) {
	const marker = "marker-value"
	for _, body := range []string{
		"provider: testmail\naddresses: " + marker,
		"provider: testmail\naddresses:\n    receive: {" + marker + ": x}",
		"provider: testmail\naddresses:\n    " + marker + ": a\n    " + marker + ": b",
		"provider: testmail\naddresses:\n    receive: [" + marker + "\n",
	} {
		if _, err := Decode(strings.NewReader(serviceYAML(body)), mailCatalog{}); err == nil || strings.Contains(err.Error(), marker) {
			t.Errorf("Decode(%q) = %v, want an error that quotes nothing", body, err)
		}
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := NewStore(path, mailCatalog{})
	cfg := store.New()
	cfg.Services["mail"] = Service{Provider: "testmail", Addresses: map[string]string{"receive": "imap://" + marker}}
	if err := store.Save(cfg); err == nil || strings.Contains(err.Error(), marker) {
		t.Errorf("Save() = %v, want a refusal that quotes nothing", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the refused configuration was written: %v", err)
	}
}

// A connection of a service with a wrong address stays locked, so nothing reaches a provider or a secret.
func TestAFaultyAddressLocksItsConnections(t *testing.T) {
	text := serviceYAML("provider: testmail\naddresses:\n    receive: imap://a.example.test") +
		"credentials:\n    key:\n        type: keyring\nconnections:\n    work:\n        service: mail\n        credential: key\n"
	cfg, err := Decode(strings.NewReader(text), mailCatalog{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Resolve("work", ""); err == nil {
		t.Error("Resolve() hands out a connection with an unencrypted address")
	}
}

// The addresses survive every way a configuration is copied, saved and renamed, and resolve to one spelling with
// the port that counts.
func TestAddressesAreCarriedAndResolved(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "config.yaml"), mailCatalog{})
	cfg := store.New()
	written := map[string]string{"receive": "imap+starttls://Mail.Example.Test", "send": "smtps://mail.example.test:4650"}
	cfg.Services["mail"] = Service{Provider: "testmail", Addresses: written}
	cfg.Credentials["key"] = Credential{Type: CredentialTypeKeyring}
	cfg.Connections["work"] = Connection{Service: "mail", Credential: "key"}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, rev, err := store.LoadVersioned()
	if err != nil {
		t.Fatal(err)
	}
	clone := loaded.Clone()
	clone.Services["mail"].Addresses["send"] = "smtps://moved.example.test"
	if got := loaded.Services["mail"].Addresses["send"]; got != written["send"] {
		t.Errorf("a clone shares the addresses: %q", got)
	}
	if changed, err := store.RevisionOf(clone); err != nil || changed == rev {
		t.Errorf("RevisionOf() = %q, %v, want another revision for another address", changed, err)
	}
	if _, err := loaded.RenameService("mail", "post"); err != nil {
		t.Fatal(err)
	}
	resolved, err := loaded.Resolve("work", "")
	want := []ServiceAddress{{"receive", "imap+starttls://mail.example.test:1143"}, {"send", "smtps://mail.example.test:4650"}}
	if err != nil || !slices.Equal(resolved.Addresses, want) || resolved.BaseURL != "" {
		t.Fatalf("Resolve() = %+v, %v, want %+v", resolved, err, want)
	}
	receive, ok := resolved.Address("receive")
	if !ok || receive != (Address{Form: AddressIMAPStartTLS, Host: "mail.example.test", Port: 1143}) {
		t.Errorf("Address() = %+v, %v", receive, ok)
	}
	if _, ok := resolved.Address("other"); ok {
		t.Error("an address the service does not have was found")
	}
}

func TestAddressDeclarationsAreChecked(t *testing.T) {
	good, _ := (mailCatalog{}).ProviderMetadata("testmail")
	if err := good.ValidateAddresses(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*ProviderMetadata){
		"twice":               func(m *ProviderMetadata) { m.Addresses[1].Purpose = "receive" },
		"no purpose":          func(m *ProviderMetadata) { m.Addresses[0].Purpose = "" },
		"no German label":     func(m *ProviderMetadata) { m.Addresses[0].LabelDE = "" },
		"no form":             func(m *ProviderMetadata) { m.Addresses[0].Forms = nil },
		"unencrypted form":    func(m *ProviderMetadata) { m.Addresses[0].Forms = []AddressFormMetadata{{Form: "imap", Port: 143}} },
		"no required address": func(m *ProviderMetadata) { m.Addresses[0].Optional = true },
		"a base URL as well":  func(m *ProviderMetadata) { m.DefaultBaseURL = "https://a.example.test" },
	} {
		bad, _ := (mailCatalog{}).ProviderMetadata("testmail")
		if change(&bad); bad.ValidateAddresses() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestMaskAddress(t *testing.T) {
	for raw, want := range map[string]string{
		"imaps://a.example.test:993": "imaps://a.example.test:993", "https://a.example.test/x": "https://a.example.test/x",
		"marker-value": SecretMask, "imaps://user:marker-value" + "@a.example.test": SecretMask, "imap://a.example.test": SecretMask,
	} {
		if got := MaskAddress(raw); got != want {
			t.Errorf("MaskAddress(%q) = %q, want %q", raw, got, want)
		}
	}
}

// addressCodes are the problems TestServiceAddressesAreValidated provokes.
func addressCodes() map[string]bool {
	return map[string]bool{CodeInvalidAddress: true, CodeAddressMissing: true, CodeUnknownAddress: true,
		CodeAddressesUnsupported: true}
}

// An accepted address stays readable once normalized, and an undeclared key, which may be a pasted secret, is
// never shown but still tells two entries apart.
func TestServiceAddressesStayReadableAndHideUndeclaredKeys(t *testing.T) {
	if _, err := ParseAddress("https://a.example.test/"+strings.Repeat("ü", 700), anyForm()); err == nil {
		t.Error("an address is accepted that is too long once escaped")
	}
	addresses := New(nil).ServiceAddresses(Service{Provider: "none", Addresses: map[string]string{"marker-one": "x", "marker-two": "x"}})
	if len(addresses) != 2 || addresses[0].Purpose == addresses[1].Purpose || strings.Contains(addresses[0].Purpose+addresses[1].Purpose, "marker") {
		t.Errorf("ServiceAddresses() = %+v, want two hidden keys", addresses)
	}
}

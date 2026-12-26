package vault

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestProxySettingsValidate(t *testing.T) {
	valid := func(proxy, exceptions string, environment bool) error {
		s := DefaultSettings()
		s.Proxy, s.ProxyExceptions, s.EnvironmentProxy = proxy, exceptions, environment
		return s.Validate()
	}
	password := strings.Join([]string{"proxy", "canary"}, "-")
	for _, address := range []string{"http://proxy.invalid", "https://proxy.invalid:8443",
		"socks5://agent:" + password + "@proxy.invalid:1080"} {
		if err := valid(address, ".intern.invalid,10.0.0.0/8", false); err != nil {
			t.Errorf("a valid address was refused: %v", err)
		}
	}
	for _, address := range []string{"proxy.invalid:3128", "ftp://proxy.invalid", "http://", "http://:80",
		"http://proxy.invalid/", "http://proxy.invalid?a=1", "http://proxy.invalid#a", "http://proxy.invalid\n",
		"http://agent:" + password + "@proxy.invalid/x", "http://agent:xxxxx" + "@proxy.invalid",
		"http://" + strings.Repeat("a", maxProxyLength) + ".invalid"} {
		if err := valid(address, "", false); err == nil || strings.Contains(err.Error(), password) {
			t.Errorf("address of %d bytes: error %v, want a refusal without the password", len(address), err)
		}
	}
	for name, err := range map[string]error{
		"exceptions alone":    valid("", "a.invalid", false),
		"control character":   valid("http://proxy.invalid", "a\n", false),
		"long exceptions":     valid("http://proxy.invalid", strings.Repeat("a", maxProxyExceptionsLength+1), false),
		"proxy and the other": valid("http://proxy.invalid", "", true),
	} {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if got := (Settings{Proxy: "http://agent:" + password + "@proxy.invalid"}).ShownProxy(); strings.Contains(got, password) {
		t.Error("ShownProxy shows the password")
	}
}

// The schema rises only while a proxy setting is used, and the check value covers every one of them.
func TestProxySettingsDocument(t *testing.T) {
	plain := DefaultSettings()
	if got := documentOf(plain).Schema; got != settingsSchemaVersion {
		t.Errorf("schema without proxy settings = %d", got)
	}
	plain.KeepUnlocked = true
	if got := documentOf(plain).Schema; got != keepUnlockedSchemaVersion {
		t.Errorf("schema kept unlocked = %d", got)
	}
	used := plain
	used.EnvironmentProxy = true
	doc := documentOf(used)
	if doc.Schema != proxySchemaVersion || !doc.KeepUnlocked {
		t.Fatalf("document = %+v", doc)
	}
	base, _ := settingsMACInput(doc)
	for name, change := range map[string]func(*settingsDocument){
		"proxy":       func(d *settingsDocument) { d.Proxy = "http://proxy.invalid" },
		"exceptions":  func(d *settingsDocument) { d.ProxyExceptions = "a.invalid" },
		"environment": func(d *settingsDocument) { d.EnvironmentProxy = false },
	} {
		changed := doc
		change(&changed)
		if input, _ := settingsMACInput(changed); string(input) == string(base) {
			t.Errorf("the check value does not cover %s", name)
		}
	}
	first, second := doc, doc
	first.Proxy, first.ProxyExceptions = "a\n\"\"", ""
	second.Proxy, second.ProxyExceptions = "a", "\"\"\n"
	one, _ := settingsMACInput(first)
	two, _ := settingsMACInput(second)
	if string(one) == string(two) {
		t.Error("a text can forge a line of the check value")
	}
}

// Proxy settings survive the file, and a file the check value does not cover never turns the protection off.
func TestProxySettingsOnlyCountUnderTheCheckValue(t *testing.T) {
	v := tokenVault(t)
	s := DefaultSettings()
	s.EnvironmentProxy = true
	if err := v.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if got, err := v.Settings(); err != nil || got != s {
		t.Fatalf("Settings() = %+v, %v", got, err)
	}
	recipient, err := v.Recipient()
	if err != nil {
		t.Fatal(err)
	}
	forged := documentOf(s)
	for name, doc := range map[string]settingsDocument{
		"wrong check value": forged,
		"unknown schema":    {Schema: 5, UpdateHandover: "handover", EnvironmentProxy: true},
	} {
		doc.MAC = "00"
		plain, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		writeSettings(t, v, recipient, string(plain))
		if got, err := v.Settings(); !errors.Is(err, ErrSettingsUntrusted) || got.EnvironmentProxy || got.Proxy != "" {
			t.Errorf("%s: %+v, %v, want the safe settings", name, got, err)
		}
	}
}

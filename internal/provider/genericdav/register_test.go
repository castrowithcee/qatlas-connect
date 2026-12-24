package genericdav

import (
	"context"
	"encoding/json"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

func TestParseAddress(t *testing.T) {
	good := map[string][2]string{
		"https://dav.example.org":           {"https://dav.example.org", ""},
		"https://DAV.Example.org:443/":      {"https://dav.example.org", ""},
		"https://dav.example.org:8443/a/b/": {"https://dav.example.org:8443", "a/b"},
		" https://dav.example.org/dav%20x ": {"https://dav.example.org", "dav x"},
		"https://[2001:db8::1]:8443/remote": {"https://[2001:db8::1]:8443", "remote"},
	}
	for raw, want := range good {
		origin, segments, err := parseAddress(raw)
		if err != nil || origin != want[0] || strings.Join(segments, "/") != want[1] {
			t.Errorf("parseAddress(%q) = %q, %v, %v, want %v", raw, origin, segments, err, want)
		}
	}
	for _, raw := range []string{"", "dav.example.org", "http://dav.example.org", "ftp://dav.example.org",
		(&url.URL{Scheme: "https", User: url.UserPassword("user", "pw"), Host: "dav.example.org"}).String(), "https://dav.example.org/?a=b", "https://dav.example.org/#f",
		"https://dav.example.org/a/../b", "https://dav.example.org/%2e%2e/b", "https://dav.example.org/a%2Fb",
		"https://dav.example.org/a%5Cb", `https://dav.example.org/a\b`, "https://dav.example.org//a",
		"https://dav.example.org/a%00", "https://dav.example.org:0/", "https://dav.example.org:99999/",
		"https://dav.example.org/ a"} {
		_, _, err := parseAddress(raw)
		if err == nil {
			t.Errorf("parseAddress(%q) was accepted", raw)
		} else if raw != "" && strings.Contains(err.Error(), raw) {
			t.Errorf("the error quotes the value: %v", err)
		}
	}
}

func TestCredentialRules(t *testing.T) {
	for value, ok := range map[string]bool{"reader": true, "reader@example.org": true, "Jörg Müller": true,
		"": false, "a:b": false, "a\tb": false, "a\x7fb": false, strings.Repeat("u", 256): true, strings.Repeat("u", 257): false} {
		if validUsername(value) != ok {
			t.Errorf("validUsername(%q) = %v", value, !ok)
		}
	}
	for value, ok := range map[string]bool{"x": true, "pässwörd with spaces": true, "": false, "a\nb": false,
		"a\x00b": false, "\xff\xfe": false, strings.Repeat("p", 1024): true, strings.Repeat("p", 1025): false} {
		if validPassword(value) != ok {
			t.Errorf("validPassword(%q) = %v", value, !ok)
		}
	}
}

func TestAnUnusableAddressIsRefusedBeforeAnySecretIsRead(t *testing.T) {
	reads := 0
	secrets := secret.NewWith(func(string) string { reads++; return "x" }, nil, nil, nil)
	_, err := Open(context.Background(), resolved("http://dav.example.org", "calendar/work"), secrets, nil)
	if classOfErr(err) != provider.ClassProviderError || strings.Contains(err.Error(), "http://") || reads != 0 {
		t.Errorf("err = %v, reads = %d", err, reads)
	}
}

func TestOpenRegistersEveryFormOfTheSecret(t *testing.T) {
	red := &redact.Redactor{}
	f := newFake(t, serverOf(nil))
	useTransport(t, f)
	freeLimiter(t, f.URL)
	client, err := Open(context.Background(), resolved(f.URL, "calendar/work"), resolver(red), red)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{passValue, userValue + ":" + passValue, client.Auth, strings.TrimPrefix(client.Auth, "Basic ")} {
		if got := red.Apply("x " + leak + " y"); strings.Contains(got, leak) {
			t.Errorf("%q survives redaction", leak)
		}
	}
	if client.Identity != "this account" || client.Server.Name != "server" {
		t.Errorf("client = %+v", client)
	}
}

func checkDescriptor(t *testing.T, d capability.Descriptor) {
	t.Helper()
	parts := strings.Split(d.ID, ".")
	effect, confirmation := capability.EffectRead, capability.ConfirmationNone
	if change, ok := map[string]capability.Effect{"create": capability.EffectCreate, "update": capability.EffectUpdate,
		"delete": capability.EffectDelete}[parts[2]]; ok {
		effect, confirmation = change, capability.ConfirmationRequired
	}
	if d.Risk.Effect != effect || d.Risk.Confirmation != confirmation || !d.Risk.OpenWorld ||
		d.RequiresToolAllowList != (parts[2] == "delete") {
		t.Errorf("%s = %+v", d.ID, d.Risk)
	}
	sensitivity := map[string]string{"calendars": collectionsSensitivity, "address-books": collectionsSensitivity,
		"events": eventsSensitivity, "tasks": tasksSensitivity, "contacts": contactsSensitivity}[strings.Split(d.ID, ".")[1]]
	if d.Risk.DataSensitivity != sensitivity {
		t.Errorf("%s sensitivity = %q", d.ID, d.Risk.DataSensitivity)
	}
	if !json.Valid(d.InputSchema) || !json.Valid(d.OutputSchema) {
		t.Errorf("%s has an invalid schema", d.ID)
	}
	if strings.Contains(d.Description+d.Title, "Infomaniak") {
		t.Errorf("%s names a provider", d.ID)
	}
}

func TestRegisterPublishesTheTools(t *testing.T) {
	reg := capability.NewRegistry()
	if err := Register(reg); err != nil {
		t.Fatalf("Register() = %v", err)
	}
	var got []string
	for _, d := range reg.Provider(Provider) {
		got = append(got, d.ID)
		checkDescriptor(t, d)
	}
	sort.Strings(got)
	want := []string{"dav.address-books.create", "dav.address-books.delete", "dav.address-books.list",
		"dav.address-books.update", "dav.calendars.create", "dav.calendars.delete", "dav.calendars.list",
		"dav.calendars.update", "dav.contacts.create", "dav.contacts.delete",
		"dav.contacts.get", "dav.contacts.list", "dav.contacts.update", "dav.events.create", "dav.events.delete",
		"dav.events.get", "dav.events.list", "dav.events.update", "dav.tasks.create", "dav.tasks.delete",
		"dav.tasks.get", "dav.tasks.list", "dav.tasks.update"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tool IDs = %v, want %v", got, want)
	}
	checkMetadata(t, reg)
}

func checkMetadata(t *testing.T, reg *capability.Registry) {
	t.Helper()
	meta, ok := reg.ProviderMetadata(Provider)
	if !ok || meta.Name != "Calendar and contacts (other provider)" || meta.NameDE != "Kalender und Kontakte (anderer Anbieter)" ||
		!strings.Contains(meta.Description, "CalDAV") || !strings.Contains(meta.Description, "CardDAV") {
		t.Errorf("metadata = %+v", meta)
	}
	if !meta.Target.Required || len(meta.Target.Kinds) != 2 || len(meta.Profiles) != 4 || !meta.Profiles[0].Recommended ||
		len(meta.Profiles[0].Tools) != 8 {
		t.Errorf("targets and profiles = %+v", meta)
	}
	checkWritingProfiles(t, meta.Profiles[1:])
	if len(meta.SecretRoles) != 2 || meta.SecretRoles[0].Name != "username" || meta.SecretRoles[1].Name != "password" {
		t.Errorf("roles = %+v", meta.SecretRoles)
	}
}

func TestIDsOfTheGetToolsReach255Bytes(t *testing.T) {
	for _, d := range []capability.Descriptor{eventsGet, tasksGet, contactsGet} {
		if !strings.Contains(string(d.InputSchema), `"id":{"type":"string","minLength":1,"maxLength":255}`) {
			t.Errorf("%s = %s", d.ID, d.InputSchema)
		}
	}
}

func TestTargetsOfTheReadTools(t *testing.T) {
	ok, missing := reaches(tasksList.ID, []string{"addressbook/main"})
	if ok || len(missing) != 1 || missing[0] != "calendar/ID" {
		t.Errorf("reaches = %v, %v", ok, missing)
	}
	if ok, _ = reaches(tasksList.ID, []string{"calendar/work"}); !ok {
		t.Error("a calendar target does not reach the task tools")
	}
}

// checkWritingProfiles expects the read tools plus a create and an update, and never a delete.
func checkWritingProfiles(t *testing.T, profiles []config.ToolProfile) {
	t.Helper()
	for _, profile := range profiles {
		if profile.Recommended || len(profile.Tools) != 12 {
			t.Errorf("profile %s = %+v", profile.ID, profile)
		}
		for _, id := range profile.Tools {
			if strings.HasSuffix(id, ".delete") {
				t.Errorf("profile %s grants %s", profile.ID, id)
			}
		}
	}
}

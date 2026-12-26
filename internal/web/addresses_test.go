package web

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// relayMetadata is a synthetic provider with two addresses and no base URL.
var relayMetadata = config.ProviderMetadata{
	ID: "relay", Name: "Relay", Description: "a synthetic test provider with two servers", NoBaseURL: true,
	Addresses: []config.AddressMetadata{
		{Purpose: "receive", Label: "Server to receive", LabelDE: "Empfang", Help: "The server you receive from", HelpDE: "Hilfe",
			Forms: []config.AddressFormMetadata{{Form: config.AddressIMAPS}, {Form: config.AddressIMAPStartTLS}}},
		{Purpose: "send", Label: "Server to send", LabelDE: "Versand", Help: "The server you send through", HelpDE: "Hilfe",
			Forms: []config.AddressFormMetadata{{Form: config.AddressSMTPS}}},
	},
	DefaultEffects: []config.Effect{config.EffectRead}, SupportedEffects: []config.Effect{config.EffectRead},
	SecretRoles: []config.SecretRole{{Name: "token", Description: "the token"}},
}

const (
	relayReceive = "imaps://in.example.test:993"
	relaySend    = "smtps://out.example.test:465"
)

func relayForm(extra url.Values) url.Values {
	v := url.Values{
		"provider": {"relay"}, "service": {newServiceChoice}, "svcname": {"relay-svc"},
		"addr_host_receive": {"in.example.test"}, "addr_port_receive": {"993"}, "addr_form_receive": {"imaps"},
		"addr_shown_receive": {"imaps"}, "addr_host_send": {"out.example.test"}, "addr_port_send": {""},
		"addr_form_send": {"smtps"}, "credential": {newCredentialChoice}, "credname": {"relay-cred"},
		"credstorage": {"vault"}, "connname": {"relay-conn"}, "permmode": {"default"}, "access": {"effects"},
	}
	for key, values := range extra {
		v[key] = values
	}
	return v
}

func assertBody(t *testing.T, page, body string, want ...string) {
	t.Helper()
	for _, text := range want {
		if !strings.Contains(body, text) {
			t.Errorf("%s lacks %q:\n%s", page, text, body)
		}
	}
}

func TestGuidedConnectionAsksForEveryAddress(t *testing.T) {
	s, _, _ := newApprovalWebFixture(t)
	cookie, _ := coupleAndApprove(t, s, s.vault)
	body := s.request(t, http.MethodGet, "/connections/new?provider=relay", s.addr, cookie, nil).Body.String()
	assertBody(t, "build page", body, "Server to receive", "The server you receive from", "Server to send",
		`name="addr_port_receive" value="993"`, `name="addr_port_send" value="465"`,
		"Encrypted after STARTTLS (required)", "Encrypted from the start of the connection (TLS)")
	if strings.Contains(body, "New service base URL") {
		t.Error("a provider without a base URL is asked for one")
	}
}

func TestGuidedConnectionWithTwoAddresses(t *testing.T) {
	s, store, v := newApprovalWebFixture(t)
	tested := ""
	s.tester = func(_ context.Context, connection string) (provider.Class, string, error) {
		tested = connection
		return provider.ClassOK, "", nil
	}
	cookie, csrf := coupleAndApprove(t, s, v)

	review := s.request(t, http.MethodGet, "/connections/new/review?"+relayForm(nil).Encode(), s.addr, cookie, nil)
	body := review.Body.String()
	assertBody(t, "review page", body, "Server to receive: in.example.test:993", "Server to send: out.example.test:465")

	rec := s.postForm(t, "/connections/new/review", s.addr, cookie, "http://"+s.addr, csrf,
		relayForm(url.Values{"cfgver": {extractHiddenValue(t, body, "cfgver")}, "secret_token": {"synthetic-token"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create status = %d: %s", rec.Code, rec.Body.String())
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	got := cfg.Services["relay-svc"]
	if got.BaseURL != "" || got.Addresses["receive"] != relayReceive || got.Addresses["send"] != relaySend {
		t.Fatalf("service = %+v", got)
	}
	open, err := approval.Pending(cfg, v)
	if err != nil || slices.ContainsFunc(open.Open, func(c approval.Change) bool { return c.Connection == "relay-conn" }) {
		t.Errorf("the new connection stays open: %v, %v", open, err)
	}

	detail := s.postForm(t, "/connections/relay-conn/test", s.addr, cookie, "http://"+s.addr, csrf, url.Values{}).Body.String()
	if tested != "relay-conn" {
		t.Errorf("tested %q", tested)
	}
	assertBody(t, "test result", detail, "Test succeeded", "Server to receive: in.example.test:993",
		"Server to send: out.example.test:465")
	certs := s.request(t, http.MethodGet, "/services/relay-svc/certificates", s.addr, cookie, nil).Body.String()
	assertBody(t, "certificates page", certs, "Server to receive: in.example.test:993", "Server to send: out.example.test:465")
	build := s.request(t, http.MethodGet, "/connections/new?provider=relay", s.addr, cookie, nil).Body.String()
	assertBody(t, "build page", build, "relay-svc: your secret goes to Server to receive: in.example.test:993",
		"Server to send: out.example.test:465")
}

func TestGuidedConnectionRefusesAddressInput(t *testing.T) {
	const pasted = "imaps://pasted.example.test"
	for name, tc := range map[string]struct {
		field, value, want string
	}{
		"whole address": {"addr_host_receive", pasted, "without a scheme"},
		"port in name":  {"addr_host_receive", "pasted.example.test:993", "port field"},
		"bad port":      {"addr_port_send", "70000", "from 1 to 65535"},
		"missing":       {"addr_host_send", "", "Server to send: enter the server name"},
		"user in name":  {"addr_host_send", "someone@", "not a server name"},
	} {
		t.Run(name, func(t *testing.T) {
			s, _, _, _ := newConnectionTestServer(t, nil)
			cookie, _ := coupleAndApprove(t, s, nil)
			path := "/connections/new/review?" + relayForm(url.Values{tc.field: {tc.value}}).Encode()
			body := s.request(t, http.MethodGet, path, s.addr, cookie, nil).Body.String()
			assertBody(t, "build page", body, tc.want)
			if strings.Contains(body, "pasted.example.test") || strings.Contains(body, "someone@") {
				t.Errorf("the refused text is shown again:\n%s", body)
			}
		})
	}
}

// Every refused part is dropped, not only the one the message names.
func TestRefusedAddressPartsAreNotShownAgain(t *testing.T) {
	for name, parts := range map[string][2]string{
		"no name, pasted port":  {"", "pasted-secret"},
		"bad name, pasted port": {"pasted-secret@", "pasted-secret"},
		"pasted name, bad port": {"pasted-secret@host", "70000"},
	} {
		t.Run(name, func(t *testing.T) {
			s, _, _, _ := newConnectionTestServer(t, nil)
			cookie, _ := coupleAndApprove(t, s, nil)
			form := relayForm(url.Values{"addr_host_send": {parts[0]}, "addr_port_send": {parts[1]}})
			body := s.request(t, http.MethodGet, "/connections/new/review?"+form.Encode(), s.addr, cookie, nil).Body.String()
			if strings.Contains(body, "pasted-secret") || strings.Contains(body, "70000") {
				t.Errorf("a refused part is shown again:\n%s", body)
			}
		})
	}
}

func TestAnExistingServiceDropsTheNewAddressFields(t *testing.T) {
	if got := parseConnectionForm(relayForm(url.Values{"service": {"relay-svc"}})).Addresses; got != nil {
		t.Errorf("addresses = %v, want none", got)
	}
	if got := parseConnectionForm(relayForm(nil)).Addresses; len(got) != 2 {
		t.Errorf("addresses = %v, want both of the new service", got)
	}
}

func TestPortFollowsTheChosenEncryption(t *testing.T) {
	a := relayMetadata.Addresses[0]
	if got := filledAddress(a, addressValues{Port: "993", Form: "imap+starttls", Shown: "imaps"}).Port; got != "143" {
		t.Errorf("default port = %q, want it to follow", got)
	}
	if got := filledAddress(a, addressValues{Port: "1993", Form: "imap+starttls", Shown: "imaps"}).Port; got != "1993" {
		t.Errorf("typed port = %q, want it kept", got)
	}
}

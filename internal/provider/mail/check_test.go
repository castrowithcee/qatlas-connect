package mail

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/imapsmtp"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

type checkCase struct {
	name    string
	b       behaviour
	purpose string // empty: the check passes
	fault   imapsmtp.Fault
	class   provider.Class
}

func checkCases(startTLS bool) []checkCase {
	encryption := imapsmtp.FaultEncryption
	cases := []checkCase{
		{"works", behaviour{}, "", "", provider.ClassOK},
		{"receive down", behaviour{downReceive: true}, purposeReceive, imapsmtp.FaultUnreachable, provider.ClassUnreachable},
		{"send down", behaviour{downSend: true}, purposeSend, imapsmtp.FaultUnreachable, provider.ClassUnreachable},
		{"wrong name", behaviour{certHost: "other.example.invalid"}, purposeReceive, imapsmtp.FaultCertificate, provider.ClassTLS},
		{"untrusted", behaviour{untrusted: true}, purposeReceive, imapsmtp.FaultCertificate, provider.ClassTLS},
		{"send login", behaviour{sendPass: "other"}, purposeSend, imapsmtp.FaultLogin, provider.ClassAuth},
	}
	// A server that speaks plain text refuses the STARTTLS command, or is no TLS server at all.
	receiveClass, sendClass := provider.ClassTLS, provider.ClassTLS
	if startTLS {
		receiveClass, sendClass = provider.ClassProviderError, provider.ClassProviderError
	}
	return append(cases,
		checkCase{"receive without encryption", behaviour{plain: "receive"}, purposeReceive, encryption, receiveClass},
		checkCase{"send without encryption", behaviour{plain: "send"}, purposeSend, encryption, sendClass})
}

// The test names the server and the reason, sends nothing, and no credential leaves before verified TLS.
func TestConnectionCheck(t *testing.T) {
	for _, startTLS := range []bool{false, true} {
		for _, c := range checkCases(startTLS) {
			c.b.startTLS = startTLS
			name := c.name
			if startTLS {
				name += " (STARTTLS)"
			}
			t.Run(name, func(t *testing.T) { runCheck(t, c) })
		}
	}
}

func runCheck(t *testing.T, c checkCase) {
	e := newEnvironment(t, c.b, map[string][]string{"c": nil})
	resolved, err := e.cfg.Resolve("c", "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := secret.ForConnection(context.Background(), resolved)
	err = Check(ctx, resolved, e.secrets, e.red)
	var failed *ServerError
	switch {
	case c.purpose == "" && err != nil:
		t.Fatalf("Check() = %v", err)
	case c.purpose != "" && (!errors.As(err, &failed) || failed.Purpose != c.purpose || failed.Fault != c.fault ||
		failed.Class != c.class):
		t.Fatalf("Check() = %+v (%v), want %s %s %s", failed, err, c.purpose, c.fault, c.class)
	}
	assertCheckWire(ctx, t, e, resolved, c.class, err)
}

// assertCheckWire holds what every check must keep: no secret or server text in the error, the class the core
// reads, nothing sent, and no password in plain text.
func assertCheckWire(ctx context.Context, t *testing.T, e *environment, resolved *config.Resolved,
	want provider.Class, checked error) {
	t.Helper()
	class, err := TestConnection(ctx, resolved, e.secrets, e.red)
	if err != nil || class != want {
		t.Errorf("TestConnection() = %q, %v, want %q", class, err, want)
	}
	if checked != nil && (strings.Contains(checked.Error(), e.s.password) || strings.Contains(checked.Error(), "CANARY")) {
		t.Errorf("error %q carries a secret or server text", checked)
	}
	if strings.Contains(e.s.smtpWire.String(), "MAIL FROM") {
		t.Error("the check sent a message")
	}
	if strings.Contains(e.s.raw.String(), e.s.password) {
		t.Error("the password left in plain text")
	}
}

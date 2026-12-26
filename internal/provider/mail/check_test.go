package mail

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/mailtest"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/imapsmtp"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

type checkCase struct {
	name    string
	b       mailtest.Behaviour
	purpose string // empty: the check passes
	fault   imapsmtp.Fault
	class   provider.Class
}

func checkCases(startTLS bool) []checkCase {
	encryption := imapsmtp.FaultEncryption
	cases := []checkCase{
		{"works", mailtest.Behaviour{}, "", "", provider.ClassOK},
		{"receive down", mailtest.Behaviour{DownReceive: true}, purposeReceive, imapsmtp.FaultUnreachable, provider.ClassUnreachable},
		{"send down", mailtest.Behaviour{DownSend: true}, purposeSend, imapsmtp.FaultUnreachable, provider.ClassUnreachable},
		{"wrong name", mailtest.Behaviour{CertHost: "other.example.invalid"}, purposeReceive, imapsmtp.FaultCertificate, provider.ClassTLS},
		{"untrusted", mailtest.Behaviour{Untrusted: true}, purposeReceive, imapsmtp.FaultCertificate, provider.ClassTLS},
		{"send login", mailtest.Behaviour{SendPass: "other"}, purposeSend, imapsmtp.FaultLogin, provider.ClassAuth},
	}
	// A server that speaks plain text refuses the STARTTLS command, or is no TLS server at all.
	receiveClass, sendClass := provider.ClassTLS, provider.ClassTLS
	if startTLS {
		receiveClass, sendClass = provider.ClassProviderError, provider.ClassProviderError
	}
	return append(cases,
		checkCase{"receive without encryption", mailtest.Behaviour{Plain: "receive"}, purposeReceive, encryption, receiveClass},
		checkCase{"send without encryption", mailtest.Behaviour{Plain: "send"}, purposeSend, encryption, sendClass})
}

// The test names the server and the reason, sends nothing, and no credential leaves before verified TLS.
func TestConnectionCheck(t *testing.T) {
	for _, startTLS := range []bool{false, true} {
		for _, c := range checkCases(startTLS) {
			c.b.StartTLS = startTLS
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
	class, err := TestConnection(ctx, resolved, e.secrets, e.red)
	var failed *provider.TestFailure
	switch {
	case class != c.class:
		t.Fatalf("TestConnection() = %q, %v, want %q", class, err, c.class)
	case c.purpose == "" && err != nil:
		t.Fatalf("TestConnection() = %v", err)
	case c.purpose != "":
		label := map[string]string{purposeReceive: "Server to receive", purposeSend: "Server to send"}[c.purpose]
		if !errors.As(err, &failed) || failed.Class != c.class ||
			!strings.Contains(failed.Text, label+" failed: "+faultTexts[c.fault]) {
			t.Fatalf("TestConnection() = %v, want %s %s", err, c.purpose, c.fault)
		}
	}
	assertCheckWire(t, e, err)
}

// Both servers are asked and named; a certificate problem of the second one decides the class.
func TestConnectionCheckNamesEveryFailedServer(t *testing.T) {
	for _, c := range []struct {
		b     mailtest.Behaviour
		class provider.Class
	}{
		{mailtest.Behaviour{DownReceive: true, DownSend: true}, provider.ClassUnreachable},
		{mailtest.Behaviour{DownReceive: true, Plain: "send"}, provider.ClassTLS},
	} {
		e := newEnvironment(t, c.b, map[string][]string{"c": nil})
		resolved, err := e.cfg.Resolve("c", "")
		if err != nil {
			t.Fatal(err)
		}
		class, err := TestConnection(secret.ForConnection(context.Background(), resolved), resolved, e.secrets, e.red)
		if class != c.class || err == nil || !strings.Contains(err.Error(), "Server to receive failed: ") ||
			!strings.Contains(err.Error(), "Server to send failed: ") {
			t.Errorf("TestConnection() = %q, %v, want %q and both servers", class, err, c.class)
		}
	}
}

// assertCheckWire holds what every check must keep: no secret or server text in the error, nothing sent, and no
// password in plain text.
func assertCheckWire(t *testing.T, e *environment, checked error) {
	t.Helper()
	if checked != nil && (strings.Contains(checked.Error(), e.s.Password) || strings.Contains(checked.Error(), "CANARY")) {
		t.Errorf("error %q carries a secret or server text", checked)
	}
	if strings.Contains(e.s.SMTPWire.String(), "MAIL FROM") {
		t.Error("the check sent a message")
	}
	if strings.Contains(e.s.Raw.String(), e.s.Password) {
		t.Error("the password left in plain text")
	}
}

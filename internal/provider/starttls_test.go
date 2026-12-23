package provider

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// mailServer is a loopback server that says greeting, answers each command it reads with the next of answers,
// and then takes the TLS handshake with cert. It keeps everything it read before and after the handshake.
type mailServer struct {
	addr string
	mu   sync.Mutex
	read strings.Builder
}

func (s *mailServer) seen() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read.String()
}

func newMailServer(t *testing.T, cert tls.Certificate, greeting string, answers ...string) *mailServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &mailServer{addr: listener.Addr().String()}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			s.serve(conn, cert, greeting, answers)
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() { _ = listener.Close(); <-done })
	return s
}

func (s *mailServer) serve(conn net.Conn, cert tls.Certificate, greeting string, answers []string) {
	keep := func(data []byte) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.read.Write(data)
	}
	_, _ = io.WriteString(conn, greeting)
	for _, answer := range answers {
		line := make([]byte, 0, 64)
		for one := make([]byte, 1); !strings.HasSuffix(string(line), "\n"); line = append(line, one[0]) {
			if _, err := conn.Read(one); err != nil {
				return
			}
		}
		keep(line)
		_, _ = io.WriteString(conn, answer)
	}
	server := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}})
	if server.Handshake() == nil {
		data, _ := io.ReadAll(server)
		keep(data)
	}
}

const smtpHello = "250-mail.test\r\n250-SIZE 1000\r\n250 STARTTLS\r\n"

// The certificate behind STARTTLS is read as one behind TLS is, and nothing but the fixed words reaches the
// server.
func TestServerCertificateBehindSTARTTLS(t *testing.T) {
	cert := deviceCert(t, nil, nil)
	const imapWords, smtpWords = "a STARTTLS\r\n", "EHLO localhost\r\nSTARTTLS\r\n"
	for name, tt := range map[string]struct {
		form     config.AddressForm
		greeting string
		answers  []string
		seen     string
		want     CertificateFinding
	}{
		"IMAP": {config.AddressIMAPStartTLS, "* OK [CAPABILITY IMAP4rev1] ready\r\n",
			[]string{"* CAPABILITY IMAP4rev1\r\na OK begin\r\n"}, imapWords, CertificateUnknown},
		"SMTP":                         {config.AddressSMTPStartTLS, "220-hello\r\n220 ready\r\n", []string{smtpHello, "220 go\r\n"}, smtpWords, CertificateUnknown},
		"IMAP with TLS from the start": {config.AddressIMAPS, "", nil, "", CertificateUnknown},
		"SMTP with TLS from the start": {config.AddressSMTPS, "", nil, "", CertificateUnknown},
		"IMAP refused":                 {config.AddressIMAPStartTLS, "* OK\r\n", []string{"a NO not here\r\n"}, imapWords, CertificateUnread},
		"IMAP logged in already":       {config.AddressIMAPStartTLS, "* PREAUTH ready\r\n", nil, "", CertificateUnread},
		"IMAP closing":                 {config.AddressIMAPStartTLS, "* OK\r\n", []string{"* BYE\r\na OK\r\n"}, imapWords, CertificateUnread},
		"SMTP refused":                 {config.AddressSMTPStartTLS, "220 ready\r\n", []string{smtpHello, "454 not now\r\n"}, smtpWords, CertificateUnread},
		"SMTP busy":                    {config.AddressSMTPStartTLS, "421 busy\r\n", nil, "", CertificateUnread},
		"another protocol":             {config.AddressIMAPStartTLS, "220 ready\r\n", nil, "", CertificateUnread},
		"IMAP with injected words": {config.AddressIMAPStartTLS, "* OK\r\n",
			[]string{"a OK begin\r\n* OK injected\r\n"}, imapWords, CertificateUnread},
		"SMTP with injected words": {config.AddressSMTPStartTLS, "220 ready\r\n",
			[]string{smtpHello, "220 go\r\n250 injected\r\n"}, smtpWords, CertificateUnread},
		"endless greeting": {config.AddressSMTPStartTLS, strings.Repeat("220-more\r\n", maxPlainBytes/8), nil, "", CertificateUnread},
		"endless line":     {config.AddressIMAPStartTLS, "* OK " + strings.Repeat("x", 2*maxPlainBytes), nil, "", CertificateUnread},
	} {
		t.Run(name, func(t *testing.T) {
			server := newMailServer(t, cert, tt.greeting, tt.answers...)
			got := ReadServerCertificate(t.Context(), ServerCertificateRequest{BaseURL: string(tt.form) + "://" + server.addr})
			if got.Finding != tt.want || (got.PEM != "") != (tt.want == CertificateUnknown) {
				t.Errorf("finding = %v, want %v", got.Finding, tt.want)
			}
			if server.seen() != tt.seen {
				t.Errorf("the server read %q, want %q", server.seen(), tt.seen)
			}
		})
	}
}

// A server that says nothing holds the read only as long as the caller allows.
func TestServerCertificateBehindSTARTTLSEndsInTime(t *testing.T) {
	server := newMailServer(t, tls.Certificate{}, "")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	got := ReadServerCertificate(ctx, ServerCertificateRequest{BaseURL: "imap+starttls://" + server.addr})
	if got != (ServerCertificate{}) || time.Since(start) > 4*time.Second {
		t.Errorf("%+v after %v, want nothing at once", got, time.Since(start))
	}
}

// The certificates of a service count for each of its addresses by host and port, over HTTP, for a TLS connection
// and after STARTTLS, and for no other address, not even another port of the same host.
func TestServiceCertificatesCountForEveryAddress(t *testing.T) {
	cert := deviceCert(t, nil, nil)
	receive := newMailServer(t, cert, "")
	submit := newMailServer(t, cert, "220 ready\r\n", smtpHello, "220 go\r\n")
	other := newMailServer(t, cert, "")
	ctx := secret.ForConnection(t.Context(), &config.Resolved{Name: "mail", Provider: "testmail",
		CACertificates: certPEM(cert.Certificate[0]), Addresses: []config.ServiceAddress{
			{Purpose: "receive", URL: "imaps://" + receive.addr}, {Purpose: "send", URL: "smtp+starttls://" + submit.addr}}})
	handshake := func(addr string, form config.AddressForm) error {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if err := startTLS(conn, form); err != nil {
			t.Fatal(err)
		}
		return tls.Client(conn, TLSConfig(ctx, Trust{Sealed: true}, "127.0.0.1", addr)).HandshakeContext(ctx)
	}
	if err := handshake(receive.addr, config.AddressIMAPS); err != nil {
		t.Errorf("first address: %v", err)
	}
	if err := handshake(submit.addr, config.AddressSMTPStartTLS); err != nil {
		t.Errorf("address with STARTTLS: %v", err)
	}
	if err := handshake(other.addr, config.AddressIMAPS); err == nil {
		t.Error("another port trusts the certificates of the service")
	}

	web, _ := countingServer(t)
	here := config.ServiceAddress{Purpose: "feed", URL: web.URL}
	bound := func(addresses ...config.ServiceAddress) context.Context {
		return secret.ForConnection(t.Context(), &config.Resolved{Name: "feed", Provider: "both",
			BaseURL: "https://a.example.test", CACertificates: serverPEM(web), Addresses: addresses})
	}
	if err := send(bound(here), Trust{Sealed: true}, web.URL); err != nil {
		t.Errorf("https address: %v", err)
	}
	if err := send(bound(), Trust{Sealed: true}, web.URL); err == nil {
		t.Error("an address the service does not have trusts its certificates")
	}
}

// Each stored certificate that alone makes the server trusted is told by its position.
func TestServerCertificateSaysWhichStoredOnesFit(t *testing.T) {
	cert, unrelated := deviceCert(t, nil, nil), deviceCert(t, func(*x509.Certificate) {}, nil)
	server := newDevice(t, cert)
	got := ReadServerCertificate(t.Context(), ServerCertificateRequest{BaseURL: server.url,
		Trusted: certPEM(unrelated.Certificate[0]) + certPEM(cert.Certificate[0])})
	if got.Finding != CertificateTrusted || got.Fits != 2 || !got.Unneeded {
		t.Errorf("%+v, want only the second certificate to fit", got)
	}
}

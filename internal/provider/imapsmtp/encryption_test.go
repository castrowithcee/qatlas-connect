package imapsmtp

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"io"
	"log"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/ratelimit"
)

const testPassword = "example-password"

// wireLog collects everything a test server read and wrote outside and inside TLS.
type wireLog struct {
	mu   sync.Mutex
	text strings.Builder
}

func (w *wireLog) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.text.Write(p)
}

func (w *wireLog) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.text.String()
}

// recordedListener copies the raw bytes every connection receives, so a test sees what left in plain text.
type recordedListener struct {
	net.Listener
	raw *wireLog
}

func (l recordedListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	return recordedConn{conn, l.raw}, err
}

type recordedConn struct {
	net.Conn
	raw *wireLog
}

func (c recordedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	_, _ = c.raw.Write(p[:n])
	return n, err
}

// certificateFor returns a self-signed server certificate for host and its PEM form.
func certificateFor(t *testing.T, host string) (tls.Certificate, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key},
		string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// serveIMAP starts an in-memory IMAP server. A server for StartTLS without offered refuses the command.
func serveIMAP(t *testing.T, listener net.Listener, cert tls.Certificate, encryption Encryption, offered bool, wire io.Writer) {
	user := imapmemserver.NewUser(mailbox, testPassword)
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	memory := imapmemserver.New()
	memory.AddUser(user)
	options := &imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return memory.NewSession(), nil, nil
		},
		Caps: imap.CapSet{imap.CapIMAP4rev1: {}}, DebugWriter: wire, Logger: log.New(io.Discard, "", 0),
		InsecureAuth: !offered,
	}
	config := &tls.Config{Certificates: []tls.Certificate{cert}}
	if encryption == ImplicitTLS {
		listener = tls.NewListener(listener, config)
	} else if offered {
		options.TLSConfig = config
	}
	server := imapserver.New(options)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
}

// serveSMTP starts a submission server that accepts one login and every message.
func serveSMTP(listener net.Listener, cert tls.Certificate, encryption Encryption, offered bool, wire io.Writer) {
	config := &tls.Config{Certificates: []tls.Certificate{cert}}
	if encryption == ImplicitTLS {
		listener = tls.NewListener(listener, config)
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go submission(conn, config, encryption == StartTLS && offered, wire)
		}
	}()
}

func submission(conn net.Conn, config *tls.Config, offered bool, wire io.Writer) {
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	say := func(line string) { _, _ = io.WriteString(conn, line+"\r\n") }
	say("220 ready")
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		_, _ = io.WriteString(wire, line)
		switch verb, _, _ := strings.Cut(strings.TrimSpace(line), " "); verb {
		case "EHLO":
			say("250-localhost")
			if offered {
				say("250-STARTTLS")
			}
			say("250 AUTH PLAIN")
		case "STARTTLS":
			say("220 go ahead")
			secured := tls.Server(conn, config)
			if secured.Handshake() != nil {
				return
			}
			conn, reader, offered = secured, bufio.NewReader(secured), false
		case "AUTH":
			say("235 ok")
		case "DATA":
			say("354 go ahead")
			for line != ".\r\n" {
				if line, err = reader.ReadString('\n'); err != nil {
					return
				}
			}
			say("250 queued")
		default:
			say("250 ok")
		}
	}
}

// encryptionCase is one server as a client meets it: certHost is the name in its certificate, trusted whether
// the service trusts that certificate, offered whether a StartTLS server offers the switch.
type encryptionCase struct {
	name             string
	encryption       Encryption
	certHost         string
	trusted, offered bool
	class            provider.Class // empty for a connection that works
	message          string
}

func encryptionCases() []encryptionCase {
	var cases []encryptionCase
	for name, encryption := range map[string]Encryption{"implicit TLS": ImplicitTLS, "STARTTLS": StartTLS} {
		cases = append(cases,
			encryptionCase{name + ", works", encryption, "localhost", true, true, "", ""},
			encryptionCase{name + ", wrong name", encryption, "other.example", true, true, provider.ClassTLS, ""},
			encryptionCase{name + ", unknown certificate", encryption, "localhost", false, true, provider.ClassTLS, ""})
	}
	return append(cases, encryptionCase{"STARTTLS, not offered", StartTLS, "localhost", true, false,
		provider.ClassProviderError, "Example Mail did not offer STARTTLS, so no credential was sent"})
}

// start listens for tc and returns the server to connect to, the context that carries its trust, and the raw
// bytes it receives.
func (tc encryptionCase) start(t *testing.T, serve func(net.Listener, tls.Certificate)) (Server, context.Context, *wireLog) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	cert, pemText := certificateFor(t, tc.certHost)
	raw := &wireLog{}
	serve(recordedListener{listener, raw}, cert)
	server := Server{Host: "localhost", Port: listener.Addr().(*net.TCPAddr).Port, Encryption: tc.encryption}
	resolved := &config.Resolved{BaseURL: "https://" + server.Addr()}
	if tc.trusted {
		resolved.CACertificates = pemText
	}
	return server, secret.ForConnection(context.Background(), resolved), raw
}

func (tc encryptionCase) check(t *testing.T, err error, raw, wire *wireLog) {
	t.Helper()
	if tc.class == "" {
		if err != nil {
			t.Fatalf("err = %v", err)
		}
	} else if classOf(err) != tc.class || !strings.Contains(err.Error(), tc.message) {
		t.Errorf("err = %v (%q), want class %q and %q", err, classOf(err), tc.class, tc.message)
	}
	encoded := base64.StdEncoding.EncodeToString([]byte("\x00" + mailbox + "\x00" + testPassword))
	for _, sent := range []string{testPassword, encoded} {
		if strings.Contains(raw.String(), sent) {
			t.Errorf("the password left in plain text: %q", raw)
		}
		if tc.class != "" && strings.Contains(wire.String(), sent) {
			t.Errorf("a refused connection carried the password: %q", wire)
		}
	}
}

func clientOf(service *Service) *Client {
	service.Name = "Example Mail"
	return &Client{service: service, scope: scope{mailbox: mailbox}, password: testPassword, limiter: ratelimit.NewRegistry(0).For("test")}
}

// Both ways to TLS log in on IMAP only over a verified connection.
func TestIMAPEncryption(t *testing.T) {
	for _, tc := range encryptionCases() {
		t.Run(tc.name, func(t *testing.T) {
			wire := &wireLog{}
			server, ctx, raw := tc.start(t, func(l net.Listener, cert tls.Certificate) {
				serveIMAP(t, l, cert, tc.encryption, tc.offered, wire)
			})
			conn, err := clientOf(&Service{IMAP: server}).connect(ctx, "test")
			if err == nil {
				_, err = conn.client.List("", "INBOX", nil).Collect()
				conn.close()
			}
			tc.check(t, err, raw, wire)
		})
	}
}

// Both ways to TLS submit a message only over a verified connection.
func TestSMTPEncryption(t *testing.T) {
	for _, tc := range encryptionCases() {
		t.Run(tc.name, func(t *testing.T) {
			wire := &wireLog{}
			server, ctx, raw := tc.start(t, func(l net.Listener, cert tls.Certificate) {
				serveSMTP(l, cert, tc.encryption, tc.offered, wire)
			})
			msg := &outgoing{raw: []byte("Subject: x\r\n\r\nx\r\n"), from: mailbox, rcpts: []string{"a@example.net"}}
			err := clientOf(&Service{SMTP: server}).smtpSend(ctx, "test", msg, defaultTimeout)
			tc.check(t, err, raw, wire)
			if tc.class != "" && !strings.HasSuffix(err.Error(), "the message was not sent") {
				t.Errorf("err = %v, want it to say that nothing was sent", err)
			}
		})
	}
}

// A server that claims a login before the switch, which anyone on the way could forge, never gets one.
func TestIMAPRefusesPreauthBeforeStartTLS(t *testing.T) {
	tc := encryptionCase{encryption: StartTLS, certHost: "localhost", trusted: true, class: provider.ClassUnreachable}
	wire := &wireLog{}
	server, ctx, raw := tc.start(t, func(l net.Listener, cert tls.Certificate) {
		go func() {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			_, _ = io.WriteString(conn, "* PREAUTH [CAPABILITY IMAP4rev1 STARTTLS] ready\r\n")
			line, _ := bufio.NewReader(conn).ReadString('\n')
			tag, _, _ := strings.Cut(line, " ")
			_, _ = io.WriteString(conn, tag+" OK begin\r\n")
			_, _ = io.Copy(wire, tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}}))
		}()
	})
	_, err := clientOf(&Service{IMAP: server}).connect(ctx, "test")
	tc.check(t, err, raw, wire)
	if !strings.Contains(raw.String(), "STARTTLS") {
		t.Errorf("the client did not ask for STARTTLS: %q", raw)
	}
}

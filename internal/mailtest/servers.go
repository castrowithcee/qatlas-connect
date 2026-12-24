// Package mailtest runs a local IMAP and SMTP server pair for tests. Only tests import it.
package mailtest

import (
	"bufio"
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
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// Behaviour is how the test servers of one test differ from a well-behaved pair.
type Behaviour struct {
	StartTLS    bool // both servers switch with STARTTLS instead of TLS from the start
	Caps        imap.CapSet
	Plain       string // "receive" or "send": that server speaks plain text and offers no STARTTLS
	CertHost    string // name in both certificates, default localhost
	Untrusted   bool   // the service does not trust the certificates
	SendPass    string // password the sending server takes, default the account's
	LoginName   string
	DownReceive bool
	DownSend    bool
	// Wrap replaces the IMAP session, to make the server answer differently.
	Wrap func(imapserver.Session, *imapserver.Conn) imapserver.Session
}

// Wire collects what one side of the servers read or wrote.
type Wire struct {
	mu   sync.Mutex
	text strings.Builder
}

func (w *Wire) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.text.Write(p)
}

func (w *Wire) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.text.String()
}

// recorded copies the raw bytes every connection receives, so a test sees what left in plain text.
type recorded struct {
	net.Listener
	raw      *Wire
	accepted *atomic.Int32
}

func (l recorded) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.accepted.Add(1)
	return recordedConn{conn, l.raw}, nil
}

type recordedConn struct {
	net.Conn
	raw *Wire
}

func (c recordedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	_, _ = c.raw.Write(p[:n])
	return n, err
}

// Servers is a running pair.
type Servers struct {
	IMAPAddr, SMTPAddr string
	PEM                string
	User               *imapmemserver.User
	Password           string
	// raw is every byte the servers read; wire is what they read and wrote after any TLS.
	Raw, IMAPWire, SMTPWire *Wire
	Accepted                atomic.Int32
}

func certificate(t *testing.T, host string) (tls.Certificate, string) {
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

func randomPassword(t *testing.T) string {
	t.Helper()
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func listen(t *testing.T, s *Servers) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return recorded{l, s.Raw, &s.Accepted}
}

// New starts a pair that stops with the test.
func New(t *testing.T, b Behaviour) *Servers {
	t.Helper()
	if b.CertHost == "" {
		b.CertHost = "localhost"
	}
	if b.LoginName == "" {
		b.LoginName = "login-name"
	}
	s := &Servers{Password: randomPassword(t), Raw: &Wire{}, IMAPWire: &Wire{}, SMTPWire: &Wire{}}
	cert, pemText := certificate(t, b.CertHost)
	if !b.Untrusted {
		s.PEM = pemText
	}
	imapListener, smtpListener := listen(t, s), listen(t, s)
	s.IMAPAddr, s.SMTPAddr = address(imapListener), address(smtpListener)
	s.serveIMAP(t, imapListener, cert, b)
	s.serveSMTP(smtpListener, cert, b)
	if b.DownReceive {
		_ = imapListener.Close()
	}
	if b.DownSend {
		_ = smtpListener.Close()
	}
	return s
}

// address names the listener by the host its certificate is checked against.
func address(l net.Listener) string {
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return "localhost:" + port
}

func (s *Servers) serveIMAP(t *testing.T, listener net.Listener, cert tls.Certificate, b Behaviour) {
	t.Helper()
	s.User = imapmemserver.NewUser(b.LoginName, s.Password)
	if err := s.User.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	memory := imapmemserver.New()
	memory.AddUser(s.User)
	caps := b.Caps
	if caps == nil {
		caps = imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapMove: {}, imap.CapUIDPlus: {}, imap.CapSpecialUse: {}}
	}
	options := &imapserver.Options{
		NewSession: func(conn *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			if b.Wrap != nil {
				return b.Wrap(memory.NewSession(), conn), nil, nil
			}
			return memory.NewSession(), nil, nil
		},
		Caps: caps, DebugWriter: s.IMAPWire, Logger: log.New(io.Discard, "", 0),
	}
	config := &tls.Config{Certificates: []tls.Certificate{cert}}
	switch {
	case b.Plain == "receive":
		options.InsecureAuth = true
	case b.StartTLS:
		options.TLSConfig = config
	default:
		listener = tls.NewListener(listener, config)
		options.InsecureAuth = true
	}
	server := imapserver.New(options)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
}

func (s *Servers) serveSMTP(listener net.Listener, cert tls.Certificate, b Behaviour) {
	config := &tls.Config{Certificates: []tls.Certificate{cert}}
	if !b.StartTLS && b.Plain != "send" {
		listener = tls.NewListener(listener, config)
	}
	password := b.SendPass
	if password == "" {
		password = s.Password
	}
	login := b.LoginName
	offer := b.StartTLS && b.Plain != "send"
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go (&submission{conn: conn, config: config, offered: offer, login: login, password: password,
				wire: s.SMTPWire}).serve()
		}
	}()
}

type submission struct {
	conn            net.Conn
	config          *tls.Config
	offered         bool
	login, password string
	wire            io.Writer
	reader          *bufio.Reader
}

func (s *submission) say(line string) { _, _ = io.WriteString(s.conn, line+"\r\n") }

func (s *submission) serve() {
	defer func() { _ = s.conn.Close() }()
	s.reader = bufio.NewReader(s.conn)
	s.say("220 ready")
	for {
		line, err := s.reader.ReadString('\n')
		if err != nil || !s.answer(line) {
			return
		}
	}
}

// answer handles one command; false ends the connection.
func (s *submission) answer(line string) bool {
	_, _ = io.WriteString(s.wire, line)
	switch verb, rest, _ := strings.Cut(strings.TrimSpace(line), " "); verb {
	case "EHLO":
		s.say("250-localhost")
		if s.offered {
			s.say("250-STARTTLS")
		}
		s.say("250 AUTH PLAIN")
	case "STARTTLS":
		s.say("220 go ahead")
		secured := tls.Server(s.conn, s.config)
		if secured.Handshake() != nil {
			return false
		}
		s.conn, s.reader, s.offered = secured, bufio.NewReader(secured), false
	case "AUTH":
		_, initial, _ := strings.Cut(rest, " ")
		decoded, _ := base64.StdEncoding.DecodeString(initial)
		if string(decoded) == "\x00"+s.login+"\x00"+s.password {
			s.say("235 ok")
		} else {
			s.say("535 5.7.8 SERVER-TEXT-CANARY")
		}
	case "DATA":
		s.say("354 go ahead")
		return s.readData()
	case "QUIT":
		s.say("221 bye")
		return false
	default:
		s.say("250 ok")
	}
	return true
}

func (s *submission) readData() bool {
	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			return false
		}
		_, _ = io.WriteString(s.wire, line)
		if line == ".\r\n" {
			s.say("250 queued")
			return true
		}
	}
}

// Addresses are the service addresses of the pair.
func (s *Servers) Addresses(startTLS bool) map[string]string {
	receive, send := "imaps://", "smtps://"
	if startTLS {
		receive, send = "imap+starttls://", "smtp+starttls://"
	}
	return map[string]string{"receive": receive + s.IMAPAddr, "send": send + s.SMTPAddr}
}

// Folder creates the folder name, marked with the given SPECIAL-USE attributes.
func (s *Servers) Folder(t *testing.T, name string, use ...imap.MailboxAttr) {
	t.Helper()
	if name != "INBOX" {
		if err := s.User.Create(name, nil); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	if len(use) == 0 {
		return
	}
	// The memory server has no way to mark a folder with SPECIAL-USE but its field.
	box := reflect.ValueOf(s.User).Elem().FieldByName("mailboxes").MapIndex(reflect.ValueOf(name))
	field := box.Elem().FieldByName("specialUse")
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Set(reflect.ValueOf(use))
}

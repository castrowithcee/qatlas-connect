package mail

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

// behaviour is how the test servers of one test differ from a well-behaved pair.
type behaviour struct {
	startTLS    bool // both servers switch with STARTTLS instead of TLS from the start
	caps        imap.CapSet
	plain       string // "receive" or "send": that server speaks plain text and offers no STARTTLS
	certHost    string // name in both certificates, default localhost
	untrusted   bool   // the service does not trust the certificates
	sendPass    string // password the sending server takes, default the account's
	loginName   string
	downReceive bool
	downSend    bool
	// wrap replaces the IMAP session, to make the server answer differently.
	wrap func(imapserver.Session, *imapserver.Conn) imapserver.Session
}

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

// recorded copies the raw bytes every connection receives, so a test sees what left in plain text.
type recorded struct {
	net.Listener
	raw      *wireLog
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
	raw *wireLog
}

func (c recordedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	_, _ = c.raw.Write(p[:n])
	return n, err
}

type servers struct {
	imapAddr, smtpAddr string
	pem                string
	user               *imapmemserver.User
	password           string
	// raw is every byte the servers read; wire is what they read and wrote after any TLS.
	raw, imapWire, smtpWire *wireLog
	accepted                atomic.Int32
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

func listen(t *testing.T, s *servers) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return recorded{l, s.raw, &s.accepted}
}

func newServers(t *testing.T, b behaviour) *servers {
	t.Helper()
	if b.certHost == "" {
		b.certHost = "localhost"
	}
	if b.loginName == "" {
		b.loginName = "login-name"
	}
	s := &servers{password: randomPassword(t), raw: &wireLog{}, imapWire: &wireLog{}, smtpWire: &wireLog{}}
	cert, pemText := certificate(t, b.certHost)
	if !b.untrusted {
		s.pem = pemText
	}
	imapListener, smtpListener := listen(t, s), listen(t, s)
	s.imapAddr, s.smtpAddr = address(imapListener), address(smtpListener)
	s.serveIMAP(t, imapListener, cert, b)
	s.serveSMTP(smtpListener, cert, b)
	if b.downReceive {
		_ = imapListener.Close()
	}
	if b.downSend {
		_ = smtpListener.Close()
	}
	return s
}

// address names the listener by the host its certificate is checked against.
func address(l net.Listener) string {
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return "localhost:" + port
}

func (s *servers) serveIMAP(t *testing.T, listener net.Listener, cert tls.Certificate, b behaviour) {
	t.Helper()
	s.user = imapmemserver.NewUser(b.loginName, s.password)
	if err := s.user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	memory := imapmemserver.New()
	memory.AddUser(s.user)
	caps := b.caps
	if caps == nil {
		caps = imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapMove: {}, imap.CapUIDPlus: {}, imap.CapSpecialUse: {}}
	}
	options := &imapserver.Options{
		NewSession: func(conn *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			if b.wrap != nil {
				return b.wrap(memory.NewSession(), conn), nil, nil
			}
			return memory.NewSession(), nil, nil
		},
		Caps: caps, DebugWriter: s.imapWire, Logger: log.New(io.Discard, "", 0),
	}
	config := &tls.Config{Certificates: []tls.Certificate{cert}}
	switch {
	case b.plain == "receive":
		options.InsecureAuth = true
	case b.startTLS:
		options.TLSConfig = config
	default:
		listener = tls.NewListener(listener, config)
		options.InsecureAuth = true
	}
	server := imapserver.New(options)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
}

func (s *servers) serveSMTP(listener net.Listener, cert tls.Certificate, b behaviour) {
	config := &tls.Config{Certificates: []tls.Certificate{cert}}
	if !b.startTLS && b.plain != "send" {
		listener = tls.NewListener(listener, config)
	}
	password := b.sendPass
	if password == "" {
		password = s.password
	}
	login := b.loginName
	offer := b.startTLS && b.plain != "send"
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go (&submission{conn: conn, config: config, offered: offer, login: login, password: password,
				wire: s.smtpWire}).serve()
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

func (s *servers) folder(t *testing.T, name string, use ...imap.MailboxAttr) {
	t.Helper()
	if name != "INBOX" {
		if err := s.user.Create(name, nil); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	if len(use) == 0 {
		return
	}
	// The memory server has no way to mark a folder with SPECIAL-USE but its field.
	box := reflect.ValueOf(s.user).Elem().FieldByName("mailboxes").MapIndex(reflect.ValueOf(name))
	field := box.Elem().FieldByName("specialUse")
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Set(reflect.ValueOf(use))
}

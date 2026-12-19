package provider

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// deviceCert is a certificate of its own for 127.0.0.1 and device.test, changed by change; with issuer, that
// signs it and is sent along.
func deviceCert(t *testing.T, change func(*x509.Certificate), issuer *tls.Certificate) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "device"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"device.test"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	if change != nil {
		change(template)
	}
	parent, signer := template, any(key)
	var chain [][]byte
	if issuer != nil {
		if parent, err = x509.ParseCertificate(issuer.Certificate[0]); err != nil {
			t.Fatal(err)
		}
		signer, chain = issuer.PrivateKey, issuer.Certificate
	}
	der, err := x509.CreateCertificate(rand.Reader, template, parent, key.Public(), signer)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: append([][]byte{der}, chain...), PrivateKey: key}
}

func certPEM(der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// device is a TLS server on loopback that counts its connections and what it receives after the handshake.
type device struct {
	url         string
	connections atomic.Int32
	received    atomic.Int64
}

func newDevice(t *testing.T, cert tls.Certificate) *device {
	t.Helper()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	d := &device{url: "https://" + listener.Addr().String()}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			d.connections.Add(1)
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			n, _ := io.Copy(io.Discard, conn)
			d.received.Add(n)
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		<-done
		if d.received.Load() != 0 {
			t.Errorf("the server received %d bytes besides the handshake", d.received.Load())
		}
	})
	return d
}

// The finding says what stands in the way of trusting the server's certificate. Only a certificate that would
// be fine but for nobody trusting it is unknown, and nothing reaches the server but the handshake (see
// newDevice).
func TestServerCertificateFindings(t *testing.T) {
	ca := deviceCert(t, func(c *x509.Certificate) { c.IsCA, c.BasicConstraintsValid = true, true }, nil)
	self := deviceCert(t, nil, nil)
	tests := map[string]struct {
		cert    tls.Certificate
		trusted string
		want    CertificateFinding
	}{
		"self-issued":                   {self, "", CertificateUnknown},
		"self-issued, marked as CA":     {ca, "", CertificateUnknown},
		"issued by a private CA":        {deviceCert(t, nil, &ca), "", CertificateUnknown},
		"another one than before":       {self, certPEM(ca.Certificate[0]), CertificateUnknown},
		"trusted by the service":        {self, certPEM(self.Certificate[0]), CertificateTrusted},
		"its CA trusted by the service": {deviceCert(t, nil, &ca), certPEM(ca.Certificate[0]), CertificateTrusted},
		"expired": {deviceCert(t, func(c *x509.Certificate) { c.NotAfter = time.Now().Add(-time.Minute) }, nil), "",
			CertificateExpired},
		"not yet valid": {deviceCert(t, func(c *x509.Certificate) { c.NotBefore = time.Now().Add(time.Minute) }, nil), "",
			CertificateNotYetValid},
		"another name": {deviceCert(t, func(c *x509.Certificate) { c.IPAddresses = nil }, nil), "", CertificateWrongName},
		"no name":      {deviceCert(t, func(c *x509.Certificate) { c.IPAddresses, c.DNSNames = nil, nil }, nil), "", CertificateWrongName},
		"not for a server": {deviceCert(t, func(c *x509.Certificate) {
			c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		}, nil), "", CertificateUnusable},
		"too large": {deviceCert(t, func(c *x509.Certificate) {
			c.Subject.Organization = []string{strings.Repeat("x", 60<<10)}
		}, nil), "", CertificateUnread},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			server := newDevice(t, tt.cert)
			got := ReadServerCertificate(t.Context(), ServerCertificateRequest{BaseURL: server.url, Trusted: tt.trusted})
			if got.Finding != tt.want {
				t.Fatalf("finding = %v, want %v", got.Finding, tt.want)
			}
			// Only the server's own certificate, never one it sends along.
			if tt.want != CertificateUnread && got.PEM != certPEM(tt.cert.Certificate[0]) {
				t.Errorf("certificate = %q, want exactly the server's own", got.PEM)
			}
		})
	}
}

// A device that is not only at private addresses, or at the provider's preset address, is never asked, and
// the host is resolved once, so the address checked is the address asked. No proxy is used.
func TestServerCertificateAsksCheckedPrivateAddressesOnly(t *testing.T) {
	server := newDevice(t, deviceCert(t, nil, nil))
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(name, "http://127.0.0.1:1")
	}
	port := server.url[strings.LastIndex(server.url, ":"):]
	local := netip.MustParseAddr("127.0.0.1")
	tests := map[string]struct {
		found    []string
		preset   string
		want     CertificateFinding
		wantSeen int32
	}{
		"private":               {[]string{"127.0.0.1"}, "", CertificateUnknown, 1},
		"private, IPv4 in IPv6": {[]string{"::ffff:127.0.0.1"}, "https://cloud.test", CertificateUnknown, 1},
		"public":                {[]string{"203.0.113.7"}, "", CertificateNotOwnDevice, 0},
		"mixed":                 {[]string{"127.0.0.1", "203.0.113.7"}, "", CertificateNotOwnDevice, 0},
		"mixed over versions":   {[]string{"127.0.0.1", "2001:db8::7"}, "", CertificateNotOwnDevice, 0},
		"unspecified":           {[]string{"0.0.0.0"}, "", CertificateNotOwnDevice, 0},
		"preset":                {[]string{"127.0.0.1"}, "https://Device.Test./api", CertificateNotOwnDevice, 0},
		"none":                  {nil, "", CertificateUnread, 0},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			before, lookups := server.connections.Load(), 0
			got := ReadServerCertificate(t.Context(), ServerCertificateRequest{BaseURL: "https://device.test" + port,
				ProviderURL: tt.preset, Lookup: func(_ context.Context, host string) ([]netip.Addr, error) {
					if lookups++; host != "device.test" || lookups > 1 {
						return []netip.Addr{local}, nil
					}
					var addrs []netip.Addr
					for _, text := range tt.found {
						addrs = append(addrs, netip.MustParseAddr(text))
					}
					return addrs, nil
				}})
			if got.Finding != tt.want || server.connections.Load()-before != tt.wantSeen || lookups > 1 {
				t.Errorf("finding %v, %d connections, %d lookups, want %v and %d", got.Finding,
					server.connections.Load()-before, lookups, tt.want, tt.wantSeen)
			}
		})
	}
}

func TestPrivateAddresses(t *testing.T) {
	for text, want := range map[string]bool{
		"127.0.0.1": true, "10.1.2.3": true, "172.16.0.1": true, "172.32.0.1": false, "192.168.1.2": true,
		"169.254.3.4": true, "100.64.0.1": true, "100.127.255.254": true, "100.128.0.1": false, "0.0.0.0": false,
		"224.0.0.1": false, "255.255.255.255": false, "8.8.8.8": false, "::1": true, "fd00::1": true,
		"fe80::1%eth0": true, "fec0::1": false, "::": false, "ff02::1": false, "2001:db8::1": false,
		"::127.0.0.1": false, "64:ff9b::7f00:1": false, "2002:7f00:1::": false,
	} {
		if got := privateAddr(netip.MustParseAddr(text)); got != want {
			t.Errorf("privateAddr(%s) = %v, want %v", text, got, want)
		}
	}
}

// An address without TLS or without an answer tells nothing, and a server that sends without end is left.
func TestServerCertificateUnread(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	for _, url := range []string{"http://" + address, "https://" + address, "https://", "", "https://[::1"} {
		if got := ReadServerCertificate(t.Context(), ServerCertificateRequest{BaseURL: url}); got != (ServerCertificate{}) {
			t.Errorf("%q: %+v, want nothing", url, got)
		}
	}
	failing := func(context.Context, string) ([]netip.Addr, error) { return nil, errors.New("no such host") }
	if got := ReadServerCertificate(t.Context(), ServerCertificateRequest{BaseURL: "https://device.test",
		Lookup: failing}); got != (ServerCertificate{}) {
		t.Errorf("unresolved: %+v, want nothing", got)
	}

	client, server := net.Pipe()
	defer client.Close()
	go func() {
		defer server.Close()
		_, _ = io.Copy(server, strings.NewReader(strings.Repeat("x", 100)))
	}()
	if n, err := io.Copy(io.Discard, &boundedConn{Conn: client, left: 10}); n != 10 || err == nil {
		t.Errorf("read %d, %v, want an error after 10 bytes", n, err)
	}
}

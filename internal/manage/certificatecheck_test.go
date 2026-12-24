package manage

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// ownDevice is a certificate of its own for 127.0.0.1, changed by change.
func ownDevice(t *testing.T, change func(*x509.Certificate)) (tls.Certificate, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "device"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	if change != nil {
		change(template)
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key},
		string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// serveDevice serves cert on loopback and fails the test when anything but the handshake reaches it.
func serveDevice(t *testing.T, cert tls.Certificate) string {
	t.Helper()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	var received atomic.Int64
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			n, _ := io.Copy(io.Discard, conn)
			received.Add(n)
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		<-done
		if received.Load() != 0 {
			t.Errorf("the server received %d bytes besides the handshake", received.Load())
		}
	})
	return "https://" + listener.Addr().String()
}

// Encrypting approves a connection with extra certificates only for an own device that shows a certificate
// valid through exactly those; every other one stays open with its reason, whatever a proxy would show.
func TestApproveOnEncryptChecksExtraCertificates(t *testing.T) {
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "ALL_PROXY"} {
		t.Setenv(name, "http://127.0.0.1:1")
	}
	good, goodPEM := ownDevice(t, nil)
	_, otherPEM := ownDevice(t, nil)
	expired, expiredPEM := ownDevice(t, func(c *x509.Certificate) { c.NotAfter = time.Now().Add(-time.Minute) })
	nameless, namelessPEM := ownDevice(t, func(c *x509.Certificate) { c.IPAddresses = nil; c.DNSNames = []string{"device.test"} })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := "https://" + listener.Addr().String()
	_ = listener.Close()

	tests := map[string]struct {
		address, certificates string
		want                  CertificateVerdict
	}{
		"fits":                   {serveDevice(t, good), goodPEM, CertificatesFit},
		"another certificate":    {serveDevice(t, good), otherPEM, CertificatesOther},
		"one certificate beside": {serveDevice(t, good), goodPEM + otherPEM, CertificatesOther},
		"expired":                {serveDevice(t, expired), expiredPEM, CertificatesExpired},
		"wrong name":             {serveDevice(t, nameless), namelessPEM, CertificatesWrongName},
		"public address":         {"https://203.0.113.7", goodPEM, CertificatesPublicAddress},
		"unreachable":            {closed, goodPEM, CertificatesUnread},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			w := newApprovalWorld(t)
			// b has no extra certificate and is approved whatever becomes of a.
			cfg := trusting(w.base, "a", tt.address, tt.certificates)
			widen(cfg, "b")
			res := ApproveOnEncrypt(context.Background(), grantedProof(t), w.v, func() (*config.Config, error) { return cfg, nil })
			if res.ApproveErr != nil || len(res.Certificates) != 1 || res.Certificates[0].Verdict != tt.want {
				t.Fatalf("ApproveOnEncrypt() = %+v, want verdict %v", res, tt.want)
			}
			wantApproved, wantOpen := []string{"b"}, []string{"a"}
			if tt.want == CertificatesFit {
				wantApproved, wantOpen = []string{"a", "b"}, nil
			}
			if !reflect.DeepEqual(res.Approved, wantApproved) || !reflect.DeepEqual(w.open(t, cfg), wantOpen) {
				t.Errorf("approved %v, open %v, want %v and %v", res.Approved, w.open(t, cfg), wantApproved, wantOpen)
			}
		})
	}
}

// With nothing but a failed check open, nothing is approved: an empty selection must not mean everything.
func TestApproveOnEncryptApprovesNothingForAFailedCheckAlone(t *testing.T) {
	w := newApprovalWorld(t)
	_, certificates := ownDevice(t, nil)
	cfg := trusting(w.base, "a", "https://203.0.113.7", certificates)
	res := ApproveOnEncrypt(context.Background(), grantedProof(t), w.v, func() (*config.Config, error) { return cfg, nil })
	if len(res.Approved) != 0 || !reflect.DeepEqual(w.open(t, cfg), []string{"a"}) {
		t.Errorf("ApproveOnEncrypt() = %+v, open %v, want a open", res, w.open(t, cfg))
	}
}

func TestCertificateVerdict(t *testing.T) {
	stored := selfSignedPEM(t, "device")
	for want, shown := range map[CertificateVerdict]provider.ServerCertificate{
		CertificatesNotNeeded:   {Finding: provider.CertificateTrusted, TrustedWithout: true},
		CertificatesOther:       {Finding: provider.CertificateTrusted, Unneeded: true},
		CertificatesFit:         {Finding: provider.CertificateTrusted, Fits: 1},
		CertificatesNotYetValid: {Finding: provider.CertificateNotYetValid},
		CertificatesUnusable:    {Finding: provider.CertificateUnusable},
		CertificatesUnread:      {},
	} {
		if got := certificateVerdicts([]provider.ServerCertificate{shown}, stored)[0]; got != want {
			t.Errorf("certificateVerdicts(%+v) = %v, want %v", shown, got, want)
		}
	}
}

// A connection is asked about when its address changed, or when a secret it reads or releases holds no
// approval for its address.
func TestAsksForAddress(t *testing.T) {
	const old, moved = "https://old.example.test", "https://moved.example.test"
	approvals := map[string]vault.Approval{
		"gone": {Scope: vault.Scope{Credential: "own", Origin: old,
			Forward: []vault.ForwardSecret{{Name: "payload", Fields: []string{"token"}}}}},
	}
	forward := []vault.ForwardSecret{{Name: "payload", Fields: []string{"token"}}}
	mail := vault.Scope{Credential: "mail", Addresses: []vault.ServiceAddress{
		{Purpose: "receive", Address: "imaps://a.example.test:993"}, {Purpose: "send", Address: "smtps://a.example.test:465"}}}
	approvals["mail"] = vault.Approval{Scope: mail}
	diverted, starttls := mail, mail
	diverted.Addresses = []vault.ServiceAddress{mail.Addresses[0], {Purpose: "send", Address: "smtps://b.example.test:465"}}
	starttls.Addresses = []vault.ServiceAddress{mail.Addresses[0], {Purpose: "send", Address: "smtp+starttls://a.example.test:465"}}
	for name, tt := range map[string]struct {
		change approval.Change
		want   bool
	}{
		"new at the same addresses":  {approval.Change{New: true, After: mail}, false},
		"new with one of them moved": {approval.Change{New: true, After: diverted}, true},
		"new with other encryption":  {approval.Change{New: true, After: starttls}, true},
		"changed further address":    {approval.Change{Fields: []approval.FieldChange{{Field: approval.AddressField("send"), Purpose: "send"}}}, true},
		"new at another address":     {approval.Change{New: true, After: vault.Scope{Credential: "own", Origin: moved}}, true},
		"new at the same address":    {approval.Change{New: true, After: vault.Scope{Credential: "own", Origin: old}}, false},
		"never approved anywhere":    {approval.Change{New: true, After: vault.Scope{Credential: "other", Origin: old}}, true},
		"releases a known payload":   {approval.Change{New: true, After: vault.Scope{Credential: "own", Origin: old, Forward: forward}}, false},
		"releases another payload": {approval.Change{New: true, After: vault.Scope{Credential: "own", Origin: old,
			Forward: []vault.ForwardSecret{{Name: "unknown"}}}}, true},
		"changed address": {approval.Change{Fields: []approval.FieldChange{{Field: approval.FieldOrigin}}}, true},
	} {
		if got := AsksForAddress(approvals, tt.change); got != tt.want {
			t.Errorf("%s: AsksForAddress() = %v, want %v", name, got, tt.want)
		}
	}
}

// An http address checks no certificate, so it is not asked and says so; its host is shown with printable
// characters only.
func TestCheckCertificatesOfAPlainAddress(t *testing.T) {
	w := newApprovalWorld(t)
	_, certificates := ownDevice(t, nil)
	cfg := trusting(w.base, "a", "http://a%c2%9b31mred%e2%80%ae.invalid", certificates)
	res := ApproveOnEncrypt(context.Background(), grantedProof(t), w.v, func() (*config.Config, error) { return cfg, nil })
	if len(res.Certificates) != 1 || res.Certificates[0].Verdict != CertificatesPlainHTTP ||
		res.Certificates[0].Address != "a?31mred?.invalid" || len(res.Approved) != 0 {
		t.Errorf("ApproveOnEncrypt() = %+v", res)
	}
}

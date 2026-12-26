package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// canaryAwkward is a secret that JSON writes otherwise.
const canaryAwkward = "canary \"quoted\" \\ <tag> & \u00fc\nof the second line"

// sentBytes is everything a vault process sent on its channel.
type sentBytes struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (s *sentBytes) add(piece []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Write(piece)
}

// take returns what was sent since the last take.
func (s *sentBytes) take() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.data.Reset()
	return bytes.Clone(s.data.Bytes())
}

// answersFixture is an echoFixture whose vault process has everything one can have, and keeps what it sends.
type answersFixture struct {
	*echoFixture
	server *vaultproc.Server
	sent   sentBytes
	token  string
	scope  vault.Scope
}

func newAnswersFixture(t *testing.T) *answersFixture {
	t.Helper()
	f := &answersFixture{echoFixture: newEchoFixture(t)}
	if err := f.client.Lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	awaitLocked(context.Background(), f.client)
	if err := f.vault.Set("kept", "second", canaryAwkward, nil); err != nil {
		t.Fatal(err)
	}
	token, err := f.vault.CreateToken("agent", []string{"kept"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.token = token.Value
	f.serve(t)
	cfg, err := config.Load(f.path, f.registry)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := cfg.Resolve("kept", "")
	if err != nil {
		t.Fatal(err)
	}
	f.scope = secret.ScopeOf(resolved)
	return f
}

// serve starts a vault process in place of the one before.
func (f *answersFixture) serve(t *testing.T) {
	t.Helper()
	if f.server != nil {
		_ = f.server.Close()
	}
	snap, err := f.vault.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	server, err := vaultproc.NewServer(f.vault.Dir(), snap, vaultproc.ServerOptions{KeepLog: true, RetentionDays: 90, Tokens: true,
		TrustedKeys: []ssh.PublicKey{releasetest.NewSigner(t).PublicKey()}, ConfigPath: f.path,
		Execute: executeInvokes(loadVaultFixture, nil), OnSent: f.sent.add})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	f.server = server
}

// raw sends lines on a connection of its own, as no client of a release does, each once the one before was answered.
func (f *answersFixture) raw(t *testing.T, lines ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := f.client.Endpoint.Dial(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	answers := bufio.NewReader(conn)
	for _, line := range lines {
		if _, err := io.WriteString(conn, line+"\n"); err != nil {
			t.Fatal(err)
		}
		if _, err := answers.ReadString('\n'); err != nil {
			t.Fatalf("%.80s: %v", line, err)
		}
	}
	// No frame of a long operation has this kind.
	_, _ = conn.Write([]byte{99, 0, 0, 0, 0})
	_, _ = io.Copy(io.Discard, answers)
}

// hello is the first line of a client, with a challenge that holds message.
func (f *answersFixture) hello(t *testing.T, message []byte) string {
	t.Helper()
	recipient, err := kitvault.ParseRecipient(strings.TrimSpace(f.client.Recipient))
	if err != nil {
		t.Fatal(err)
	}
	var challenge bytes.Buffer
	w, err := age.Encrypt(&challenge, recipient)
	if err == nil {
		_, err = w.Write(message)
	}
	if err = errors.Join(err, w.Close()); err != nil {
		t.Fatal(err)
	}
	return helloOf(challenge.Bytes())
}

func helloOf(challenge []byte) string {
	data, _ := json.Marshal(map[string]any{"v": kitvaultproc.ProtocolVersion, "app": vaultproc.Version, "challenge": challenge})
	return string(data)
}

// malformed sends op with bodies its handler does not expect, and with one that has a field of every request.
func (f *answersFixture) malformed(t *testing.T, op string) {
	t.Helper()
	scope, _ := json.Marshal(f.scope)
	every := fmt.Sprintf(`{"credential":"kept","role":"token","scope":%s,"scopes":[%[1]s],"entry":{},"lines":["e30="],"call":"none",`+
		`"old":"x","value":"y","token":"wrong","phase":"prepare","release":{}}`, scope)
	head := func(version int) string {
		return fmt.Sprintf(`{"v":%d,"app":%d,"op":%q`, kitvaultproc.ProtocolVersion, version, op)
	}
	send := func(line string) {
		t.Helper()
		if op == "lock" || op == "handover" {
			f.serve(t) // the request before may have ended the process
		}
		f.raw(t, f.hello(t, make([]byte, 32)), line)
	}
	for _, body := range []string{every, strings.ReplaceAll(every, `"kept"`, `"other"`), `{}`, `[]`, `"text"`, `null`, `{"scope":7}`} {
		send(head(vaultproc.Version) + `,"body":` + body + `}`)
	}
	send(head(vaultproc.Version) + `}`)
	send(head(vaultproc.Version-1) + `}`)
	send(head(vaultproc.Version) + `,"body":`)
	send(head(vaultproc.Version) + `,"long":{"size":-1}}`)
	send(head(vaultproc.Version) + `,"long":{"size":3}}`)
}

func ask[T any](t *testing.T, wantErr bool, what string) func(T, error) T {
	return func(got T, err error) T {
		t.Helper()
		if (err != nil) != wantErr {
			t.Errorf("%s = %v, %v, want an error: %t", what, got, err, wantErr)
		}
		return got
	}
}

// call runs a command whose call fails or succeeds with the secret of its connection, which arrives redacted.
func (f *answersFixture) call(t *testing.T, code int, secrets string, args ...string) {
	t.Helper()
	got, stdout, stderr := runRegistry(t, f.registry, append(args, "--config", f.path)...)
	if got != code || !strings.Contains(stdout+stderr, redact.Marker) || f.echoFixture.sent.Load() != secrets {
		t.Errorf("%v: exit %d, %q, %q, want exit %d and the secret redacted", args, got, stdout, stderr, code)
	}
}

var answersEntry = invokelog.Fields{Path: "cli", Operation: "echo.pages.get", Effect: "read", Result: "success"}

// answered holds for every operation of the vault process the requests that make it say the most.
var answered = map[string]func(t *testing.T, ctx context.Context, f *answersFixture){
	"holds": func(t *testing.T, ctx context.Context, f *answersFixture) {
		changed := f.scope
		changed.Effects = []string{"read", "delete"}
		if held := ask[bool](t, false, "Holds()")(f.client.Holds(ctx, "kept", "token", f.scope)); !held {
			t.Error("Holds() = false, want true")
		}
		ask[bool](t, true, "Holds() of a changed connection")(f.client.Holds(ctx, "kept", "token", changed))
		ask[bool](t, true, "Holds() of another credential")(f.client.Holds(ctx, "shared", "user", f.scope))
	},
	"check": func(t *testing.T, ctx context.Context, f *answersFixture) {
		if err := f.client.Check(ctx, f.scope); err != nil {
			t.Errorf("Check() = %v", err)
		}
		if err := f.client.CheckCredential(ctx, f.scope, "shared"); err == nil {
			t.Error("CheckCredential() of a credential not released succeeded")
		}
	},
	"log": func(t *testing.T, ctx context.Context, f *answersFixture) {
		if err := f.client.Log(ctx, answersEntry); err != nil {
			t.Errorf("Log() = %v", err)
		}
	},
	"logcheck": func(t *testing.T, ctx context.Context, f *answersFixture) {
		if err := f.client.Log(ctx, answersEntry); err != nil {
			t.Errorf("Log() = %v", err)
		}
		_, lines := logEntries(t, filepath.Dir(f.path))
		ask[[]bool](t, false, "CheckLog()")(f.client.CheckLog(ctx, [][]byte{lines[0], []byte("no entry")}))
	},
	"approve-token": func(t *testing.T, ctx context.Context, f *answersFixture) {
		narrow := f.scope
		narrow.Connection = "through"
		if _, _, err := f.client.ApproveWithToken(ctx, f.token, []vault.Scope{narrow}, nil, nil, nil); err != nil {
			t.Errorf("ApproveWithToken() = %v", err)
		}
		if _, _, err := f.client.ApproveWithToken(ctx, "wrong", []vault.Scope{f.scope}, nil, nil, nil); err == nil {
			t.Error("ApproveWithToken() with a wrong token succeeded")
		}
	},
	"names": func(t *testing.T, ctx context.Context, f *answersFixture) {
		ask[vault.Names](t, false, "Names()")(f.client.Names(ctx))
	},
	"update": func(t *testing.T, ctx context.Context, f *answersFixture) {
		ask[vaultproc.Status](t, false, "Status()")(f.client.Status(ctx))
	},
	"status": func(t *testing.T, ctx context.Context, f *answersFixture) {
		ask[vaultproc.Status](t, false, "Status()")(f.client.Status(ctx))
	},
	"handover": func(t *testing.T, ctx context.Context, f *answersFixture) {
		if _, _, err := f.client.PrepareHandover(ctx, vaultproc.ReleaseFiles{}); err == nil {
			t.Error("PrepareHandover() without a release succeeded")
		}
	},
	// The client tells the size of each result it got with a call.
	"call": func(t *testing.T, _ context.Context, f *answersFixture) {
		f.call(t, exitOK, canaryVault+" "+canaryAwkward, "invoke", "echo.pages.get", "--connection", "kept")
	},
	"invoke": func(t *testing.T, ctx context.Context, f *answersFixture) {
		own := canaryVault + " " + canaryAwkward
		f.call(t, exitOK, own, "invoke", "echo.pages.get", "--connection", "kept")
		f.call(t, exitRuntime, own, "invoke", "echo.pages.get", "--connection", "kept", "--arg", "refuse=true")
		f.call(t, exitOK, own+" "+canaryShared, "invoke", echoChange, "--connection", "forwarding", "--arg", "secret=shared", "--confirm")
		f.call(t, exitRuntime, own+" "+canaryShared, "invoke", echoChange, "--connection", "forwarding", "--arg", "secret=shared",
			"--arg", "refuse=true", "--confirm")
		answer := ask[*vaultproc.Answer](t, false, "Invoke() of no call")(f.client.Invoke(ctx, vaultproc.Invocation{Request: []byte(`{"request":`)}))
		_ = answer.Logged(nil)
	},
	"invoke-wait": func(t *testing.T, ctx context.Context, f *answersFixture) {
		own := canaryVault + " " + canaryAwkward
		f.call(t, exitOK, own, "wait", echoWait, "--connection", "kept")
		f.call(t, exitRuntime, own, "wait", echoWait, "--connection", "kept", "--arg", "refuse=true")
		answer := ask[*vaultproc.Answer](t, false, "Invoke() of no wait")(f.client.Invoke(ctx, vaultproc.Invocation{Request: []byte(`{}`), Waits: true}))
		_ = answer.Logged(nil)
	},
	"test-connection": func(t *testing.T, ctx context.Context, f *answersFixture) {
		f.echoFixture.sent.Store("")
		opts := &Options{Config: f.path, Redactor: &redact.Redactor{}}
		svc := manage.New(config.NewStore(f.path, f.registry), nil, connlog.SurfaceTUI, opts.Redactor).
			WithConnectionCheck(connectionCheck(opts, f.registry))
		_, _, err := svc.TestConnection(ctx, "kept")
		if err == nil || !strings.Contains(err.Error(), redact.Marker) || f.echoFixture.sent.Load() != canaryVault {
			t.Errorf("test = %v, want the secret redacted", err)
		}
		ask[[]byte](t, false, "TestConnection() of no test")(f.client.TestConnection(ctx, []byte(`{}`)))
	},
	"lock": func(t *testing.T, ctx context.Context, f *answersFixture) {
		if err := f.client.Lock(ctx); err != nil && !errors.Is(err, vaultproc.ErrNotRunning) {
			t.Errorf("Lock() = %v", err)
		}
	},
}

// No answer of the vault process holds a secret of its vault, whatever a client asks for and however. An operation that
// is new needs its requests in answered.
func TestNoAnswerOfTheVaultProcessHoldsASecret(t *testing.T) {
	f := newAnswersFixture(t)
	operations := f.server.Operations()
	slices.Sort(operations)
	if names := slices.Sorted(maps.Keys(answered)); !slices.Equal(names, operations) {
		t.Fatalf("the vault process has the operations %v, the test %v", operations, names)
	}
	// A client of an earlier release asks for these. The process has no operation of these names.
	gone := []string{"get", "store-refresh"}
	for _, op := range slices.Concat(gone, operations) {
		t.Run(op, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			f.serve(t)
			f.sent.take()
			if ask, ok := answered[op]; ok {
				ask(t, ctx, f)
				f.wantNoSecretIn(t, f.sent.take())
			}
			f.malformed(t, op)
			sent := f.sent.take()
			f.wantNoSecretIn(t, sent)
			if slices.Contains(gone, op) && !bytes.Contains(sent, []byte(`"error":"unknown-operation"`)) {
				t.Error("the vault process knows the operation")
			}
		})
	}
}

// Before a client asks for anything the process proves that it holds the key, which decrypts nothing for the client.
func TestTheProofOfTheVaultProcessHoldsNoSecret(t *testing.T) {
	f := newAnswersFixture(t)
	secrets, err := os.ReadFile(filepath.Join(f.vault.Dir(), "secrets.age"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"{}", helloOf(nil), helloOf([]byte("text")), helloOf(secrets),
		f.hello(t, []byte(canaryVault)), f.hello(t, append([]byte(canaryVault), 1, 2, 3, 4, 5, 6))} {
		f.sent.take()
		f.raw(t, line)
		f.wantNoSecretIn(t, f.sent.take())
	}
}

func (f *answersFixture) wantNoSecretIn(t *testing.T, sent []byte) {
	t.Helper()
	if len(sent) == 0 {
		t.Error("the vault process sent nothing")
	}
	if value := vaulttest.Leaked(sent, canaryVault, canaryAwkward, canaryShared, f.token); value != "" {
		t.Errorf("the vault process sent %q", value)
	}
}

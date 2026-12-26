package vaultproc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-connect/internal/release"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/background"
	"github.com/castrowithcee/qatlas-kit/localipc"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// SuccessorFlag is the hidden flag of 'qconnect vault serve' that starts it as the successor of a running
// vault process. With the arguments 'vault serve --config <path>' it is the successor contract between
// releases, so it stays.
const SuccessorFlag = "--successor"

// StartTimeout bounds how long StartProcess waits for the vault process it started.
const StartTimeout = 10 * time.Second

// programName is the program's file name, which a release archive holds as bin/qconnect.
const programName = "qconnect"

// ErrNotStarted reports 'qconnect vault serve' run by hand rather than by 'qconnect vault unlock'.
var ErrNotStarted = kitvaultproc.ErrNotStarted

// serveArgs are the arguments of 'qconnect vault serve' for the configuration at configPath.
func serveArgs(configPath string, successor bool) []string {
	args := []string{"vault", "serve", "--config", configPath}
	if successor {
		args = append(args, SuccessorFlag)
	}
	return args
}

// StartProcess starts 'qconnect vault serve' for the configuration at configPath as the vault process of the
// unlocked vault snap describes, through the kit (kitvaultproc.Start): this same program, detached, handed
// the vault's key and secrets through an inherited pipe only, with the fixed environment of a vault process.
// It returns once client reaches the process.
func StartProcess(ctx context.Context, configPath string, snap vault.Snapshot, client *Client) (Status, error) {
	if !Supported {
		return Status{}, ErrUnsupported
	}
	key, err := kitvault.ParseKey(snap.Identity)
	if err != nil {
		return Status{}, errors.New("the vault key cannot be read")
	}
	d := documentOf(snap.Secrets, snap.Bindings)
	doc, err := d.encode()
	d.wipe()
	if err != nil {
		return Status{}, err
	}
	defer clear(doc)
	if err := client.check(); err != nil {
		return Status{}, err
	}
	st, err := kitvaultproc.Start(ctx, client.kit(), background.Command{Args: serveArgs(configPath, false),
		Env: processEnvironment()}, kitvault.Snapshot{Identity: key, Document: doc}, background.Options{Timeout: StartTimeout})
	if err != nil {
		return Status{}, translateStart(ctx, err)
	}
	// The process's own answer carries the settings; the kit's start status alone does not.
	if full, err := client.Status(ctx); err == nil {
		return full, nil
	}
	return statusOf(st), nil
}

// ServeOptions configure Serve.
type ServeOptions struct {
	// ConfigPath is the absolute configuration file the process was started with.
	ConfigPath string
	// Successor starts the process as the successor of a running vault process.
	Successor bool
	// TrustedKeys verify a release an update installs. Nil leaves the process without a handover, as on a
	// platform that does not hand over: an update then locks it, and it reports no update setting.
	TrustedKeys []ssh.PublicKey
	// Version is the version of the running program. A release older than it, or any release where it is
	// no release version (a development build), is not handed the vault.
	Version string
	// Clock is the time the invocation log entries of the process carry; nil means the system clock.
	Clock func() time.Time
	// Execute runs a tool call in the process; nil leaves the process without the operation.
	Execute Execute
}

// Serve is the vault process, 'qconnect vault serve', through kitvaultproc.Run. The idle time, the maximum
// unlock time, the log retention and the update setting come from settings.age, read with the key the
// process holds, never from the configuration file, which an agent may have written. A successor also takes
// the vault over from a vault process of a release before the kit's channel (see decodeEarlier).
func Serve(ctx context.Context, opts ServeOptions) error {
	if opts.Successor && opts.TrustedKeys == nil {
		return errors.New("a vault process is never handed over on this platform, so no successor starts")
	}
	run := kitvaultproc.RunOptions{Successor: opts.Successor}
	if opts.Successor {
		run.DecodeEarlier = decodeEarlier
	}
	run.Configure = func(key *kitvault.Key, _ kitvaultproc.Config, _ *localipc.Endpoint) (kitvaultproc.Config,
		*localipc.Endpoint, error) {
		cfg, err := processConfig(vault.New(filepath.Dir(opts.ConfigPath)).Dir(), key, opts)
		return cfg, nil, err
	}
	if opts.Execute != nil {
		debug.SetMemoryLimit(softMemory)
	}
	err := kitvaultproc.Run(ctx, run)
	if errors.Is(err, kitvaultproc.ErrNotStarted) {
		return ErrNotStarted
	}
	return translate(err)
}

// processConfig is the kit configuration of the vault process of the vault in vaultDir, from settings.age
// read with key, after a file under the former label was taken over (see vault.Vault.Relabel). An untrusted
// settings.age gives the defaults: the default idle time, no maximum, no log truncation, and lock on an update.
func processConfig(vaultDir string, key *kitvault.Key, opts ServeOptions) (kitvaultproc.Config, error) {
	endpoint, err := Endpoint(vaultDir)
	if err != nil {
		return kitvaultproc.Config{}, err
	}
	// A successor and a process opened with the machine key get the key without an unlock that relabels.
	if v, err := vault.OpenWithKey(vaultDir, key); err == nil {
		_ = v.Relabel()
	}
	idle, maxUnlock, retention := processSettings(vaultDir, key)
	p := newProcess(key, processOptions{vaultDir: vaultDir, keepLog: true, retentionDays: retention, tokens: true,
		update: opts.TrustedKeys != nil, clock: opts.Clock, execute: opts.Execute})
	cfg := p.config(limits{endpoint: endpoint, idleTimeout: idle, maxUnlock: maxUnlock})
	if opts.TrustedKeys != nil {
		cfg.Handover = p.handover(opts.TrustedKeys, opts.ConfigPath, opts.Version)
	}
	return cfg, nil
}

// processSettings are the idle time, the maximum unlock time and the log retention authenticated in
// settings.age, read with key; a vault kept unlocked has neither limit. An untrusted settings.age gives the
// default idle time, no maximum and a retention of zero, which never truncates.
func processSettings(vaultDir string, key *kitvault.Key) (idle, maxUnlock time.Duration, retention int) {
	settings, _ := vault.ReadSettings(vaultDir, key)
	idle, maxUnlock = settings.Limits()
	if idle <= 0 {
		idle = DefaultIdleTimeout
	}
	return idle, maxUnlock, settings.RetentionDays
}

// handover is what the process needs to hand the vault over to a successor: the release keys and namespace
// of a release after the rename, the program's name, the successor contract's arguments, and the update
// setting. version is the running program's, which a release must not be older than. The kit's limit on the
// archive and the program applies, the one the updater has.
func (p *process) handover(trusted []ssh.PublicKey, configPath, version string) *kitvaultproc.HandoverConfig {
	return &kitvaultproc.HandoverConfig{Namespace: release.Namespace, TrustedKeys: trusted, ProgramName: programName,
		SuccessorArgs: serveArgs(configPath, true), HandsOver: p.handsOver,
		Older: func(archiveName string) (bool, error) { return olderRelease(archiveName, version) }}
}

// olderRelease reports whether the release of archiveName is older than the program of version running.
func olderRelease(archiveName, running string) (bool, error) {
	name, _, err := release.ParseArchiveName(archiveName)
	if err != nil {
		return false, err
	}
	offered, err := release.ParseVersion(name)
	if err != nil {
		return false, err
	}
	current, err := release.ParseVersion(running)
	if err != nil {
		return false, err
	}
	return offered.Compare(current) < 0, nil
}

// ServerOptions configure a Server.
type ServerOptions struct {
	// IdleTimeout is how long the server holds the vault without a use of its secrets; zero means DefaultIdleTimeout.
	IdleTimeout time.Duration
	// MaxUnlock is the longest the server holds the vault; zero means no limit.
	MaxUnlock time.Duration
	// KeepLog makes the server the writer of the vault's invocation log, keeping RetentionDays days.
	KeepLog       bool
	RetentionDays int
	// Tokens lets the server approve with agent tokens and tell the vault's names.
	Tokens bool
	// TrustedKeys let the server hand over and report the update setting, as a vault process on Linux and
	// macOS does; ConfigPath is the configuration a successor is started with.
	TrustedKeys []ssh.PublicKey
	ConfigPath  string
	// Version is as ServeOptions.Version.
	Version string
	// Execute runs a tool call in the server, as ServeOptions.Execute does.
	Execute Execute
	// ReportTime is how long the log entry of a call waits for the size of its response; zero means the time a
	// vault process waits.
	ReportTime time.Duration
	// OnRequest is told the name of each of Connect's operations but a tool call before it is answered.
	OnRequest func(op string)
	// OnSent is told everything the server sends, a piece of a connection at a time. It must not keep the piece.
	OnSent func(piece []byte)
}

// toldListener tells sent what its connections send.
type toldListener struct {
	net.Listener
	sent func(piece []byte)

	mu    sync.Mutex
	conns []net.Conn
}

func (l *toldListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.conns = append(l.conns, conn)
	return toldConn{conn, l.sent}, nil
}

// end closes every connection, as the end of a process does. The kit leaves that of a lock open for it, since it
// cannot tell from a toldConn that the client is in the server's own process.
func (l *toldListener) end() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, conn := range l.conns {
		_ = conn.Close()
	}
}

type toldConn struct {
	net.Conn
	sent func(piece []byte)
}

func (c toldConn) Write(piece []byte) (int, error) {
	c.sent(piece)
	return c.Conn.Write(piece)
}

// Server is a vault process served from the calling process, with the configuration a vault process has,
// for a test that reaches it through a Client.
type Server struct {
	kit  *kitvaultproc.Server
	cfg  kitvaultproc.Config
	l    net.Listener
	done chan struct{}
	err  error
}

// NewServer listens on the channel of the vault in vaultDir and serves what snap holds from this process
// until Close.
func NewServer(vaultDir string, snap vault.Snapshot, opts ServerOptions) (*Server, error) {
	key, err := kitvault.ParseKey(snap.Identity)
	if err != nil {
		return nil, errors.New("the vault key cannot be read")
	}
	endpoint, err := Endpoint(vaultDir)
	if err != nil {
		return nil, err
	}
	idle := opts.IdleTimeout
	if idle <= 0 {
		idle = DefaultIdleTimeout
	}
	p := newProcess(key, processOptions{vaultDir: vaultDir, keepLog: opts.KeepLog, retentionDays: opts.RetentionDays,
		tokens: opts.Tokens, update: opts.TrustedKeys != nil, execute: opts.Execute, reportTime: opts.ReportTime})
	cfg := p.config(limits{endpoint: endpoint, idleTimeout: idle, maxUnlock: opts.MaxUnlock})
	if opts.OnRequest != nil {
		for op, handler := range cfg.Handlers {
			cfg.Handlers[op] = func(ctx context.Context, held *kitvaultproc.Held, body json.RawMessage) (any, error) {
				opts.OnRequest(op)
				return handler(ctx, held, body)
			}
		}
	}
	if opts.TrustedKeys != nil {
		cfg.Handover = p.handover(opts.TrustedKeys, opts.ConfigPath, opts.Version)
	}
	d := documentOf(snap.Secrets, snap.Bindings)
	doc, err := d.encode()
	d.wipe()
	if err != nil {
		return nil, err
	}
	server, err := kitvaultproc.NewServer(cfg, kitvaultproc.State{Identity: key, Document: doc}, false)
	if err != nil {
		return nil, err
	}
	l, err := endpoint.ListenWith(localipc.ListenOptions{Refused: server.Refused})
	if err != nil {
		_ = server.Close()
		return nil, err
	}
	ended := func() {}
	if opts.OnSent != nil {
		told := &toldListener{Listener: l, sent: opts.OnSent}
		l, ended = told, told.end
	}
	s := &Server{kit: server, cfg: cfg, l: l, done: make(chan struct{})}
	go func() {
		s.err = server.Serve(l)
		ended()
		close(s.done)
	}()
	return s, nil
}

// Close locks the server, as a lock request would, and waits until it overwrote what it held.
func (s *Server) Close() error {
	_ = s.kit.Close()
	<-s.done
	return s.err
}

// Operations are the names of everything a client can ask the server for, the kit's own operations included.
func (s *Server) Operations() []string {
	return slices.Concat(slices.Collect(maps.Keys(s.cfg.Handlers)), slices.Collect(maps.Keys(s.cfg.LongOperations)),
		[]string{kitvaultproc.OpStatus, kitvaultproc.OpLock, kitvaultproc.OpHandover})
}

// Done is closed once the server locked.
func (s *Server) Done() <-chan struct{} { return s.done }

// String names the server for a test's messages.
func (s *Server) String() string { return fmt.Sprintf("vault process server at %s", s.l.Addr()) }

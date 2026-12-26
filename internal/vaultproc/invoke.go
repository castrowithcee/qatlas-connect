package vaultproc

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/membudget"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/localipc"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

const (
	// groupInvoke bounds the calls of 'qconnect invoke' and the MCP server together, groupWait those of
	// 'qconnect wait'.
	groupInvoke = "invoke"
	groupWait   = "wait"
	callSlots   = 32
	invokeLimit = 60 * time.Second
	// WaitLimit is the longest call of 'qconnect wait'.
	WaitLimit = 2*time.Hour + time.Minute
	// deliveryTime is how much longer than a call its connection lasts, so the outcome of a call that its time
	// limit or its caller ended still reaches the caller. A process that locks gives a call as long.
	deliveryTime = 5 * time.Second
	// defaultReportTime is how long the log entry of a call waits for the size of its caller's response.
	defaultReportTime = 2 * time.Second
	// maxCallRequest holds the largest arguments a surface accepts, 8 MiB, and what goes with them.
	maxCallRequest = 8<<20 + 256<<10
)

// Execute runs one tool call in the vault process. It returns soon after ctx ended, whose cause is ErrNotRunning
// where the process locks.
type Execute func(ctx context.Context, call *Call) Executed

// Executed is what a tool call left.
type Executed struct {
	// Outcome is what the client gets. Every secret in it is already replaced. It holds no line feed and does not
	// begin like a request for a local file (fileMark).
	Outcome []byte
	// Entry is the log entry of the call. Its Path, Client, Session and ReqBytes are what the caller claims, and
	// the process leaves out those it does not accept; everything else is what the process found itself.
	Entry invokelog.Fields
	// Ended is closed once the handler the call gave up on returned; nil where none was started.
	Ended <-chan struct{}
}

// Call is one tool call a client sent.
type Call struct {
	// VaultDir is the vault directory the process serves.
	VaultDir string
	// Request is what the client sent, untrusted and valid only until Execute returns, which may drop it earlier.
	Request []byte
	// Waits is set for a call that has the time of 'qconnect wait'.
	Waits   bool
	Test    bool // set for a connection test, which runs no tool; see testOperation
	Secrets *CallSecrets
	// Files reaches the local files of the call, which its client opens.
	Files *CallFiles
}

// Serves reports whether the process serves the vault in vaultDir, by the rule that leads a client to its process.
func (c *Call) Serves(vaultDir string) bool {
	own, err := Endpoint(c.VaultDir)
	if err != nil {
		return false
	}
	asked, err := Endpoint(vaultDir)
	return err == nil && asked.SocketBase == own.SocketBase
}

// callOperations are the long operations that run tool calls, and the groups that bound them.
func (p *process) callOperations() (map[string]kitvaultproc.LongGroup, map[string]kitvaultproc.LongOperation) {
	run := func(group string, waits bool) kitvaultproc.LongOperation {
		return kitvaultproc.LongOperation{Group: group,
			Handler: func(ctx context.Context, session *kitvaultproc.LongSession, announced []byte) error {
				size, ok := readSize(announced)
				if !ok {
					return errBadBody
				}
				return p.runCall(ctx, session, size, &Call{VaultDir: p.vaultDir, Waits: waits,
					Secrets: &CallSecrets{process: p, session: session}})
			}}
	}
	return map[string]kitvaultproc.LongGroup{
			groupInvoke: {Slots: callSlots, MaxDuration: invokeLimit + deliveryTime, Drain: callDrain},
			// A wait answers at once after a handover. Its slot lasts for a refresh token it redeems right then.
			groupWait: {Slots: callSlots, MaxDuration: WaitLimit + deliveryTime, Drain: callDrain},
		}, map[string]kitvaultproc.LongOperation{
			opInvoke: run(groupInvoke, false), opWait: run(groupWait, true),
		}
}

// runCall runs one tool call, whose request has size bytes, and writes its log entry. It sends the id the client
// names the call by (see tellCall), asks for the request (see takeRequest), sends the outcome, one line each, and
// answers how the entry was written, with the code of callEnd. That code arrives even where the process locks,
// unless a line was cut off then. For a call that never began it is codeCallNotRun, and the client writes the entry.
func (p *process) runCall(ctx context.Context, session *kitvaultproc.LongSession, size int64, call *Call) error {
	running, callCtx, stop := p.startCall(ctx, session, call.Waits)
	defer stop()
	p.succession.enter(call.Secrets)
	defer p.succession.leave(call.Secrets)
	client := &CallFiles{session: session, ctx: ctx, callCtx: callCtx}
	defer client.close()
	client.send([]byte(running.id))
	var share *membudget.Share
	var err error
	call.Request, share, err = p.takeRequest(callCtx, session, size, func() { client.send([]byte(codeAdmitted)) })
	if err != nil {
		return endOfCall(ctx, callCtx, session, codeCallNotRun)
	}
	defer share.Release()
	call.Files = client
	executed := p.execute(membudget.With(callCtx, share), call)
	clear(call.Request)
	if call.Secrets.refused {
		return callEndUpdated(codeCallNotRun)
	}
	client.finish(executed.Outcome)
	executed.Outcome = nil
	cut := client.wasCut()
	if executed.Ended == nil {
		share.Release()
	}
	if cut && (locking(ctx, session) || updated(ctx, callCtx)) {
		// The client may not get the code, and one that gets nothing writes the entry itself.
		return endOfCall(ctx, callCtx, session, codeLogFailed)
	}
	var respBytes *int64
	if !cut {
		respBytes = p.awaitReport(ctx, running)
	}
	status := p.logCall(executed.Entry, respBytes)
	locked := locking(ctx, session)
	if executed.Ended != nil && !locked {
		// The slot stays taken while the handler runs, but the client need not wait for that.
		client.send([]byte(status))
		<-executed.Ended
	}
	return endOfCall(ctx, callCtx, session, status)
}

// awaitReport returns the size of the response the client of a call reports, nil where it reports none in time.
func (p *process) awaitReport(ctx context.Context, running *runningCall) (respBytes *int64) {
	select {
	case respBytes = <-running.report:
	case <-time.After(p.reportTime):
	case <-p.succession.done: // the client reaches the successor, which does not know the call
	case <-ctx.Done():
	}
	return respBytes
}

// locking reports whether the end of ctx, the context of session, means that the process locks.
func locking(ctx context.Context, session *kitvaultproc.LongSession) bool {
	return ctx.Err() != nil && (errors.Is(context.Cause(ctx), kitvault.ErrLocked) ||
		errors.Is(session.Vault(func(*kitvaultproc.Held) error { return nil }), kitvault.ErrLocked))
}

// runningCall is a call its client can cancel and report on while it runs.
type runningCall struct {
	id     string
	cancel context.CancelCauseFunc
	report chan *int64
}

// startCall returns the context of a call, which ends deliveryTime before ctx or with it, and that of a wait also
// with a handover, and makes the call known to tellCall until stop.
func (p *process) startCall(ctx context.Context, session *kitvaultproc.LongSession, waits bool) (*runningCall,
	context.Context, func()) {
	end, _ := ctx.Deadline() // the kit always sets one
	limited, release := context.WithDeadline(context.WithoutCancel(ctx), end.Add(-deliveryTime))
	callCtx, cancel := context.WithCancelCause(limited)
	call := &runningCall{id: rand.Text(), cancel: cancel, report: make(chan *int64, 1)}
	p.calls.Store(call.id, call)
	stopped, watched := make(chan struct{}), make(chan struct{})
	var handedOver <-chan struct{}
	if waits {
		handedOver = p.succession.done
	}
	go func() {
		defer close(watched)
		select {
		case <-stopped:
		case <-handedOver:
			cancel(ErrUpdatedDuringCall)
		case <-ctx.Done():
			switch {
			case locking(ctx, session):
				cancel(ErrNotRunning)
			case updated(ctx, callCtx):
				cancel(ErrUpdatedDuringCall)
			}
			cancel(context.Canceled)
		}
	}()
	return call, callCtx, func() {
		p.calls.Delete(call.id)
		close(stopped)
		<-watched
		cancel(nil)
		release()
	}
}

// callRequest is what the client of a running call says about it: that it gave up, or the size of the response it
// wrote, nil for none.
type callRequest struct {
	Call      string `json:"call"`
	Cancel    bool   `json:"cancel,omitempty"`
	RespBytes *int64 `json:"resp_bytes,omitempty"`
}

// tellCall hands a running call what its client says. A LongSession has no read that ends at a time limit, so this
// is a request of its own.
func (p *process) tellCall(_ context.Context, _ *kitvaultproc.Held, body json.RawMessage) (any, error) {
	var req callRequest
	if json.Unmarshal(body, &req) != nil {
		return nil, errBadBody
	}
	value, ok := p.calls.Load(req.Call)
	if !ok {
		return nil, errBadBody
	}
	call := value.(*runningCall)
	if req.Cancel {
		call.cancel(context.Canceled)
		return nil, nil
	}
	select {
	case call.report <- req.RespBytes:
	default:
	}
	return nil, nil
}

// logCall writes the entry of a call, without what its caller claims where that is no valid entry, and returns ""
// or the code of what is wrong with it.
func (p *process) logCall(entry invokelog.Fields, respBytes *int64) string {
	if entry.Validate() != nil {
		entry.Client = nil
	}
	if entry.Validate() != nil {
		entry.Path, entry.Session, entry.ReqBytes = "cli", "", nil
	}
	sized := entry
	if sized.RespBytes = respBytes; sized.Validate() == nil {
		entry = sized
	}
	if entry.Validate() != nil {
		return codeLogFailed
	}
	switch err := p.appendEntry(entry); {
	case err == nil:
		return ""
	case invokelog.Flaw(err) != nil:
		return codeExpiredLeft
	case errors.Is(err, ErrNoLog):
		return codeNoLog
	}
	return codeLogFailed
}

// callEnd is the answer that ends a call: codeCallLocked where the process locked during it, and after that the
// status logCall returned. readCallEnd reads it.
func callEnd(locked bool, status string) error {
	if locked {
		status = strings.TrimSuffix(codeCallLocked+"-"+status, "-")
	}
	if status == "" {
		return nil
	}
	return &kitvaultproc.Error{Code: status}
}

func readCallEnd(code string) (locked bool, status string) {
	status, locked = strings.CutPrefix(code, codeCallLocked)
	return locked, strings.TrimPrefix(strings.TrimPrefix(status, codeCallUpdated), "-")
}

// CallSecrets hands one tool call that runs in the vault process the secrets of the one connection it is bound
// to, under the checks a client's request passes. It is valid only while the call runs.
type CallSecrets struct {
	process *process
	session *kitvaultproc.LongSession
	scope   *vault.Scope
	// settings are those of RequestSettings, set by Take.
	settings vault.Settings
	// refused is set once Take refused the call.
	refused bool
}

// Bind binds the call to the connection scope describes. Only the first call of it counts.
func (s *CallSecrets) Bind(scope vault.Scope) {
	if s.scope == nil {
		s.scope = &scope
	}
}

// Get returns the secret of one credential role for the connection scope describes. found is false when the vault holds
// nothing for the pair. vault.ErrApprovalRequired means the vault has not approved the connection as scope describes it.
func (s *CallSecrets) Get(ctx context.Context, credential, role string, scope vault.Scope) (string, bool, error) {
	var value string
	var found bool
	err := s.reading(ctx, scope, func(d *document) error {
		held, ok, err := d.secretOf(secretRequest{Credential: credential, Role: role, Scope: &scope})
		value, found = string(held), ok
		return err
	})
	return value, found, err
}

// Approved returns vault.ErrApprovalRequired unless the vault approved the connection scope describes as it is now.
func (s *CallSecrets) Approved(ctx context.Context, scope vault.Scope) error {
	return s.reading(ctx, scope, func(d *document) error {
		if !d.Bindings.Allows(scope, scope.Credential) {
			return &kitvaultproc.Error{Code: codeApproval}
		}
		return nil
	})
}

// StoreRefreshToken replaces the refresh token of credential, the one the connection scope describes reads, with
// rotated, in the vault on disk and in the process, as long as it still holds old. It returns the refresh token stored
// afterwards: rotated, or the value an earlier writer stored instead, "" for none.
func (s *CallSecrets) StoreRefreshToken(ctx context.Context, credential string, scope vault.Scope, old,
	rotated string) (string, error) {
	var stored string
	req := storeRefreshRequest{Credential: credential, Role: config.RoleRefreshToken, Old: old, Value: rotated,
		Scope: &scope}
	err := s.section(ctx, scope, func(held *kitvaultproc.Held) (err error) {
		stored, err = s.process.refreshed(held, req)
		return err
	}, func() error {
		stored = rotated
		return s.tellRotated(ctx, req)
	})
	return stored, err
}

// section runs fn with the held vault for the connection the call is bound to, or later where a successor has the
// vault, and turns an error into the one a client gets.
func (s *CallSecrets) section(ctx context.Context, scope vault.Scope, fn func(*kitvaultproc.Held) error,
	later func() error) error {
	if s.scope == nil || !reflect.DeepEqual(*s.scope, scope) {
		return vault.ErrApprovalRequired
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	err := s.session.Vault(fn)
	if errors.Is(err, kitvaultproc.ErrHandedOver) {
		err = later()
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, kitvault.ErrLocked), errors.Is(err, kitvaultproc.ErrNotRunning):
		return ErrNotRunning
	}
	return answerError(&localipc.PeerError{PID: os.Getpid(), Err: err})
}

package vaultproc

import (
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/localipc"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

const (
	// groupInvoke bounds the calls of 'qconnect invoke' and the MCP server together.
	groupInvoke = "invoke"
	invokeSlots = 32
	invokeLimit = 60 * time.Second
	// deliveryTime is how much longer than a call its connection lasts, so the outcome of a call that its time
	// limit or its caller ended still reaches the caller.
	deliveryTime = 5 * time.Second
	// maxCallRequest holds the largest arguments a surface accepts, 8 MiB, and what goes with them.
	maxCallRequest = 8<<20 + 256<<10
)

// Execute runs one tool call in the vault process and returns its outcome, in which every secret is already
// replaced and which holds no line feed. It returns soon after ctx ended.
type Execute func(ctx context.Context, call *Call) []byte

// Call is one tool call a client sent.
type Call struct {
	// VaultDir is the vault directory the process serves.
	VaultDir string
	// Request is what the client sent, untrusted and valid only until Execute returns.
	Request []byte
	Secrets *CallSecrets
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
	return map[string]kitvaultproc.LongGroup{
			groupInvoke: {Slots: invokeSlots, MaxDuration: invokeLimit + deliveryTime},
		}, map[string]kitvaultproc.LongOperation{
			opInvoke: {Group: groupInvoke, MaxRequest: maxCallRequest, Handler: p.runCall},
		}
}

// runCall runs one tool call and sends its outcome as one line. A client that ends its data before that
// cancels the call and still gets the outcome; one that is gone cancels it as well.
func (p *process) runCall(ctx context.Context, session *kitvaultproc.LongSession, request []byte) error {
	end, _ := ctx.Deadline() // the kit always sets one
	callCtx, cancel := context.WithDeadline(ctx, end.Add(-deliveryTime))
	defer cancel()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_, _ = io.Copy(io.Discard, session)
		cancel()
	}()
	outcome := p.execute(callCtx, &Call{VaultDir: p.vaultDir, Request: request,
		Secrets: &CallSecrets{process: p, session: session}})
	_, err := session.Write(append(outcome, '\n'))
	<-ended
	return err
}

// CallSecrets hands one tool call that runs in the vault process the secrets of the one connection it is bound
// to, under the checks a client's request passes. It is valid only while the call runs.
type CallSecrets struct {
	process *process
	session *kitvaultproc.LongSession
	scope   *vault.Scope
}

// Bind binds the call to the connection scope describes. Only the first call of it counts.
func (s *CallSecrets) Bind(scope vault.Scope) {
	if s.scope == nil {
		s.scope = &scope
	}
}

// Get is Client.Get within the process.
func (s *CallSecrets) Get(ctx context.Context, credential, role string, scope vault.Scope) (string, bool, error) {
	var result getResult
	err := s.section(ctx, scope, func(held *kitvaultproc.Held) (err error) {
		result, err = s.process.secretOf(held, secretRequest{Credential: credential, Role: role, Scope: &scope})
		return err
	})
	return result.Value, result.Found, err
}

// Approved returns vault.ErrApprovalRequired unless the vault approved the connection scope describes as it is now.
func (s *CallSecrets) Approved(ctx context.Context, scope vault.Scope) error {
	return s.section(ctx, scope, func(held *kitvaultproc.Held) error {
		d, err := s.process.current(held)
		if err != nil {
			return err
		}
		defer d.wipe()
		if !d.Bindings.Allows(scope, scope.Credential) {
			return &kitvaultproc.Error{Code: codeApproval}
		}
		return nil
	})
}

// StoreRefreshToken is Client.StoreRefreshToken within the process.
func (s *CallSecrets) StoreRefreshToken(ctx context.Context, credential string, scope vault.Scope, old,
	rotated string) (string, error) {
	var result getResult
	err := s.section(ctx, scope, func(held *kitvaultproc.Held) (err error) {
		result, err = s.process.refreshed(held, storeRefreshRequest{Credential: credential,
			Role: config.RoleRefreshToken, Old: old, Value: rotated, Scope: &scope})
		return err
	})
	return result.Value, err
}

// section runs fn with the held vault for the connection the call is bound to, and turns an error into the one
// a client gets.
func (s *CallSecrets) section(ctx context.Context, scope vault.Scope, fn func(*kitvaultproc.Held) error) error {
	if s.scope == nil || !reflect.DeepEqual(*s.scope, scope) {
		return vault.ErrApprovalRequired
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	err := s.session.Vault(fn)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, kitvault.ErrLocked):
		return ErrNotRunning
	}
	return answerError(&localipc.PeerError{PID: os.Getpid(), Err: err})
}

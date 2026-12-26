package vaultproc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/localipc"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// An update hands the vault over while tool calls run. The calls of an invoke go on in this process for callDrain,
// with the secrets of their own connection (see CallSecrets.Take); a wait ends at once. The successor serves every
// new call meanwhile. Two rules keep both processes from redeeming one refresh token: a call here claims the
// credential of its connection until it has its access token, and the successor renews a credential only once this
// process answered that nobody claims it. After that answer no call here renews it any more.
//
// A renewal that runs at the handover goes on even where its call ended, but no longer than this process: callDrain
// and the few seconds the kit then waits. An answer that comes later is lost, and with it a rotated refresh token.
//
// What a refresh token was replaced with goes to the successor as a storeRefreshRequest. That request and the names
// Busy is asked for are a contract between releases.

const (
	callDrain = invokeLimit
	// predecessorPause is the time between two questions whether the predecessor still renews a credential.
	predecessorPause = 100 * time.Millisecond
	// codeCallUpdated begins the end of a call that an update cut off, as codeCallLocked does for a lock.
	codeCallUpdated = "call-updated"
	// codeRefreshConflict answers a predecessor whose refresh token the vault no longer held, so nothing was replaced.
	codeRefreshConflict = "refresh-conflict"
)

var (
	// ErrUpdatedDuringCall reports a tool call that ended because an update handed the vault over. It wraps
	// ErrOutcomeUnknown.
	ErrUpdatedDuringCall = fmt.Errorf("%w: an update of qconnect ended the call", ErrOutcomeUnknown)
	// ErrUpdatedBeforeCall reports a tool call the vault process accepted before an update and did not run.
	ErrUpdatedBeforeCall = errors.New("qconnect was updated before the call ran, so it did not run; try again")
)

// succession is what a process keeps so its calls outlive a handover.
type succession struct {
	// done is closed once a successor serves the vault.
	done chan struct{}

	mu sync.Mutex
	// calls are the calls that run.
	calls map[*CallSecrets]*keptCall
	// whole is the vault as a handover found it, for the calls that take their secrets only after it. It is dropped
	// once the successor serves and no such call is left.
	whole *document
	// settings are those of the vault as whole is it, for the same calls (see CallSecrets.RequestSettings).
	settings vault.Settings
	// renewals holds, by the name of a credential, who may renew it.
	renewals map[string]*renewal
}

// keptCall is a running call: what it keeps of the vault, nil until it took its secrets, the renewal of its
// credential, and whether it claims that one.
type keptCall struct {
	taken   bool
	kept    *document
	renewal string
	claims  bool
}

type renewal struct {
	claims int
	// over is set once this process must not renew the credential any more.
	over bool
}

func newSuccession() *succession {
	return &succession{done: make(chan struct{}), calls: map[*CallSecrets]*keptCall{}, renewals: map[string]*renewal{}}
}

func (s *succession) enter(call *CallSecrets) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls[call] = &keptCall{}
}

// leave forgets a call whose handler returned.
func (s *succession) leave(call *CallSecrets) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.calls[call]; c != nil {
		s.unclaim(c)
		c.kept.wipe()
		delete(s.calls, call)
		s.dropWhole()
	}
}

// take gives a call its part of d, or of whole where d is nil, and claims the renewal name. It reports whether there
// was anything to take from.
func (s *succession) take(call *CallSecrets, d *document, name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d == nil {
		d, call.settings = s.whole, s.settings
	}
	c := s.calls[call]
	if c == nil || c.taken || d == nil {
		return d != nil
	}
	c.taken, c.kept, c.renewal, c.claims = true, d.of(*call.scope), name, s.claimed(name)
	s.dropWhole()
	return true
}

// skip is take for a call that found the vault unreadable.
func (s *succession) skip(call *CallSecrets) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.calls[call]; c != nil {
		c.taken = true
		s.dropWhole()
	}
}

// dropWhole drops whole once nothing needs it any more. The caller holds mu.
func (s *succession) dropWhole() {
	select {
	case <-s.done:
	default:
		return
	}
	for _, c := range s.calls {
		if !c.taken {
			return
		}
	}
	s.whole.wipe()
	s.whole, s.settings = nil, vault.Settings{}
}

// reading runs fn with what the call kept. A call that kept nothing found a vault it could not read.
func (s *succession) reading(call *CallSecrets, fn func(*document) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.calls[call]; c != nil && c.kept != nil {
		return fn(c.kept)
	}
	return &kitvaultproc.Error{Code: codeUnreadable}
}

// replaced takes over the refresh token the vault holds for credential now, so no call redeems the one before.
func (s *succession) replaced(credential, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	update := func(d *document) {
		if d == nil || d.Secrets[credential] == nil {
			return
		}
		clear(d.Secrets[credential][config.RoleRefreshToken])
		d.Secrets[credential][config.RoleRefreshToken] = []byte(value)
	}
	update(s.whole)
	for _, c := range s.calls {
		update(c.kept)
	}
}

func (s *succession) renewal(name string) *renewal {
	r := s.renewals[name]
	if r == nil {
		r = &renewal{}
		s.renewals[name] = r
	}
	return r
}

// claimed claims the renewal name, unless this process must not renew it any more. The caller holds mu.
func (s *succession) claimed(name string) bool {
	r := s.renewal(name)
	if r.over {
		return false
	}
	r.claims++
	return true
}

func (s *succession) released(name string) {
	r := s.renewals[name]
	if r.claims--; r.claims == 0 && !r.over {
		delete(s.renewals, name)
	}
}

func (s *succession) unclaim(c *keptCall) {
	if c.claims {
		s.released(c.renewal)
		c.claims = false
	}
}

// endRenewals has no call of this process renew credential any more, since none knows the token to redeem.
func (s *succession) endRenewals(credential string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for call, c := range s.calls {
		if c.taken && call.scope.Credential == credential {
			s.renewal(c.renewal).over = true
		}
	}
}

// busy answers the successor whether this process may still renew the credential of name. Once it answered no, it
// does not renew it any more.
func (s *succession) busy(name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.calls {
		if !c.taken {
			return true, nil // nobody knows its credential yet
		}
	}
	r := s.renewal(name)
	if r.claims > 0 {
		return true, nil
	}
	r.over = true
	return false, nil
}

// keep reads the vault for the calls that take their secrets only after the handover that begins now.
func (s *succession) keep(vaultDir string, key *kitvault.Key) {
	settings := requestSettings(vaultDir, key)
	for range 3 {
		contents, state, err := vault.ReadContents(vaultDir, key)
		if err != nil {
			return // such a call then does not run
		}
		s.mu.Lock()
		s.whole.wipe()
		s.whole, s.settings = documentOf(contents.Secrets, contents.Bindings), settings
		s.mu.Unlock()
		// A refresh token stored meanwhile may have missed whole.
		if now, err := vault.FilesStateOf(vaultDir); err == nil && now == state {
			return
		}
	}
	s.forget()
}

// forget drops whole where no handover comes about.
func (s *succession) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.whole.wipe()
	s.whole, s.settings = nil, vault.Settings{}
}

// handedOver ends the waits, since a successor serves the vault now.
func (s *succession) handedOver() {
	s.mu.Lock()
	defer s.mu.Unlock()
	close(s.done)
	s.dropWhole()
}

// of returns a copy of what the connection scope describes may read.
func (d *document) of(scope vault.Scope) *document {
	names := []string{scope.Credential}
	for _, forward := range scope.Forward {
		names = append(names, forward.Name)
	}
	part := &document{Secrets: map[string]map[string][]byte{}, Bindings: d.Bindings}
	for _, name := range names {
		if roles, ok := d.Secrets[name]; ok {
			part.Secrets[name] = make(map[string][]byte, len(roles))
			for role, value := range roles {
				part.Secrets[name][role] = bytes.Clone(value)
			}
		}
	}
	return part
}

// Take takes the secrets of the connection the call is bound to, so it goes on with them after a handover. renewal
// names the credential of the connection (see BeginRenewal). It comes before the call's handler: after
// ErrUpdatedBeforeCall the handler must not run, and the client then asks the successor.
func (s *CallSecrets) Take(renewal string) error {
	if s.scope == nil {
		return nil
	}
	calls := s.process.succession
	err := s.session.Vault(func(held *kitvaultproc.Held) error {
		s.settings = requestSettings(s.process.vaultDir, held.Identity())
		d, err := s.process.current(held)
		if err != nil {
			return err
		}
		defer d.wipe()
		calls.take(s, d, renewal) // within the section, so a refresh token stored after it finds the call
		return nil
	})
	switch {
	case errors.Is(err, kitvaultproc.ErrHandedOver):
		if !calls.take(s, nil, renewal) {
			s.refused = true
			return ErrUpdatedBeforeCall
		}
	case err != nil:
		calls.skip(s) // the first secret the call asks for tells why
	}
	return nil
}

// reading runs fn with the vault, or after a handover with what the call took of it.
func (s *CallSecrets) reading(ctx context.Context, scope vault.Scope, fn func(*document) error) error {
	return s.section(ctx, scope, func(held *kitvaultproc.Held) error {
		d, err := s.process.current(held)
		if err != nil {
			return err
		}
		defer d.wipe()
		return fn(d)
	}, func() error { return s.process.succession.reading(s, fn) })
}

// BeginRenewal comes before the redemption of the refresh token of the credential renewal names. It returns once no
// predecessor redeems it, and the token stored then is the one to redeem. The context it returns lasts until end,
// also where an update ended the call, since the answer may hold the only refresh token that is still accepted. end
// comes after that one is stored.
func (s *CallSecrets) BeginRenewal(ctx context.Context, renewal string) (_ context.Context, end func(), err error) {
	calls := s.process.succession
	calls.mu.Lock()
	claimed := calls.claimed(renewal)
	calls.mu.Unlock()
	if !claimed {
		return nil, nil, ErrUpdatedDuringCall
	}
	release := func() {
		calls.mu.Lock()
		defer calls.mu.Unlock()
		calls.released(renewal)
	}
	for {
		// Without an answer it is busy.
		if busy, _ := s.session.PredecessorBusy(ctx, renewal); !busy {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(predecessorPause):
			continue
		}
		break
	}
	if err := ctx.Err(); err != nil {
		release()
		return nil, nil, err
	}
	lasting, cancel := outliveUpdate(ctx)
	return lasting, func() { cancel(); release() }, nil
}

// outliveUpdate returns ctx without the end an update sets it.
func outliveUpdate(ctx context.Context) (context.Context, func()) {
	lasting, cancel := context.WithCancel(context.WithoutCancel(ctx))
	expire := func() {}
	if end, ok := ctx.Deadline(); ok {
		lasting, expire = context.WithDeadline(lasting, end)
	}
	stop := context.AfterFunc(ctx, func() {
		if cause := context.Cause(ctx); !errors.Is(cause, ErrUpdatedDuringCall) && !errors.Is(cause, context.DeadlineExceeded) {
			cancel()
		}
	})
	return lasting, func() { stop(); expire(); cancel() }
}

// HasToken says that the call has its access token, so another process may renew the credential.
func (s *CallSecrets) HasToken() {
	calls := s.process.succession
	calls.mu.Lock()
	defer calls.mu.Unlock()
	if c := calls.calls[s]; c != nil {
		calls.unclaim(c)
	}
}

// tellRotated has the successor store a refresh token this process can no longer store itself.
func (s *CallSecrets) tellRotated(ctx context.Context, req storeRefreshRequest) error {
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	defer clear(data)
	err = s.session.TellSuccessor(ctx, data)
	if err == nil {
		s.process.succession.replaced(req.Credential, req.Value)
		return nil
	}
	s.process.succession.endRenewals(req.Credential)
	var code *kitvaultproc.Error
	if errors.As(err, &code) && code.Code == codeRefreshConflict {
		return nil // the vault holds another token, and the access token of this renewal still serves
	}
	return err
}

// takeRotated stores a refresh token of the predecessor under the checks of a call in this process.
func (p *process) takeRotated(held *kitvaultproc.Held, data []byte) error {
	var req storeRefreshRequest
	if json.Unmarshal(data, &req) != nil {
		return errBadBody
	}
	stored, err := p.refreshed(held, req)
	if err == nil && stored != req.Value {
		return &kitvaultproc.Error{Code: codeRefreshConflict}
	}
	return err
}

// updated reports whether an update ended a call: ctx is the context of its session, callCtx its own.
func updated(ctx, callCtx context.Context) bool {
	return errors.Is(context.Cause(ctx), kitvaultproc.ErrHandedOver) ||
		errors.Is(context.Cause(callCtx), ErrUpdatedDuringCall)
}

// endOfCall is callEnd for a call with these contexts and this session.
func endOfCall(ctx, callCtx context.Context, session *kitvaultproc.LongSession, status string) error {
	if locked := locking(ctx, session); locked || !updated(ctx, callCtx) {
		return callEnd(locked, status)
	}
	return callEndUpdated(status)
}

// callEndUpdated is callEnd for a call that an update ended.
func callEndUpdated(status string) error {
	return &kitvaultproc.Error{Code: strings.TrimSuffix(codeCallUpdated+"-"+status, "-")}
}

// invokeAtSuccessor runs a call again that the vault process did not run because it handed the vault over.
func (c *Client) invokeAtSuccessor(ctx context.Context, call Invocation) (*Answer, error) {
	answer, err := c.invokeOnce(ctx, call)
	if errors.Is(err, localipc.ErrRefused) {
		// The update replaced this program too, and the successor serves only the new one.
		err = &notRunError{ErrUpdatedBeforeCall}
	}
	return answer, err
}

// endedByUpdate reports whether err, the end of a call, says that an update ended it.
func endedByUpdate(err error) bool {
	var code *kitvaultproc.Error
	return errors.As(err, &code) && strings.HasPrefix(code.Code, codeCallUpdated) ||
		errors.Is(err, kitvaultproc.ErrHandedOver)
}

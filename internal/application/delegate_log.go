package application

import (
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// The process that calls the provider writes the log entry of a call. For a call of the vault process, its caller
// says at the start where the call comes from (logOrigin) and at the end how large its response was (VaultEntry).

// logOrigin is what the log entry of a delegated call holds on its caller's word.
type logOrigin struct {
	Path     string                `json:"path"`
	Client   *invokelog.ClientInfo `json:"client,omitempty"`
	Session  string                `json:"session,omitempty"`
	ReqBytes int64                 `json:"req_bytes"`
}

// DelayedLog is an invocation log that writes the entry of a call only once the response is written.
type DelayedLog interface {
	invokelog.Writer
	// Origin returns the session of the call and the size of the message that asked for it.
	Origin() (session string, reqBytes int64)
	// Take is Append for a call the vault process ran.
	Take(f invokelog.Fields, entry *VaultEntry) error
}

// VaultEntry is the log entry of a call the vault process ran.
type VaultEntry struct{ answer *vaultproc.Answer }

// Append completes the entry with the size of the response in f and returns what Append of an invocation log
// returns. Where the process wrote none, because it is gone or its log failed, own writes f.
func (e *VaultEntry) Append(f invokelog.Fields, own invokelog.Writer) error {
	err := e.answer.Logged(f.RespBytes)
	if err == nil || invokelog.Flaw(err) != nil {
		return err
	}
	return own.Append(f)
}

func (c *Core) logOrigin() logOrigin {
	origin := logOrigin{Path: c.invokePath, Client: c.invokeClient, ReqBytes: c.delegation.reqBytes}
	if log, ok := c.invokeLog.(DelayedLog); ok {
		origin.Session, origin.ReqBytes = log.Origin()
	}
	if (invokelog.Fields{Path: "cli", Result: "success", Client: origin.Client}).Validate() != nil {
		// The process would leave it out as well, and a name of any length could keep the call from fitting.
		origin.Client = nil
	}
	return origin
}

// appendEntry writes the entry of a call, or completes the one of the vault process.
func (c *Core) appendEntry(fields invokelog.Fields) error {
	if c.delegation.answer == nil {
		return c.invokeLog.Append(fields)
	}
	entry := &VaultEntry{answer: c.delegation.answer}
	c.delegation.answer = nil
	if log, ok := c.invokeLog.(DelayedLog); ok {
		return log.Take(fields, entry)
	}
	return entry.Append(fields, c.invokeLog)
}

// dropAnswer ends the connection to the vault process for a core that keeps no log.
func (c *Core) dropAnswer() {
	if c.delegation.answer != nil {
		_ = c.delegation.answer.Logged(nil)
		c.delegation.answer = nil
	}
}

// entryKeeper keeps the entry of a call for the vault process, which completes and writes it.
type entryKeeper struct{ entry *invokelog.Fields }

func (k *entryKeeper) Append(f invokelog.Fields) error {
	k.entry = &f
	return nil
}

// withOrigin returns the entry of a call that ended with err, on the word of its caller where it says who that is.
func (k *entryKeeper) withOrigin(call delegatedCall, err error) invokelog.Fields {
	entry := requestedNames(call.Request)
	if k.entry != nil {
		entry = *k.entry
	}
	entry.Path, entry.Client, entry.Session = call.Origin.Path, call.Origin.Client, call.Origin.Session
	entry.ReqBytes, entry.RespBytes = &call.Origin.ReqBytes, nil
	entry.Result = auditResult(err)
	return entry
}

// endedByLock reports whether err is how a call ended that its process cut off to lock.
func endedByLock(cause, err error) bool {
	return errors.Is(cause, vaultproc.ErrNotRunning) && auditResult(err) == "canceled"
}

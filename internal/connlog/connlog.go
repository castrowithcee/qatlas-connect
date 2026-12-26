// Package connlog writes the invocation log entries of qconnect's own changes to connections in the
// configuration file, one per connection that changed, and the writer that signs an entry wherever the
// vault's key is at hand. An entry names the operation, the surface the change was made on, the connection,
// and the result, never a value of the connection.
package connlog

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// The surfaces a change is made on; they are the Path of the entry.
const (
	SurfaceTUI = "tui"
	SurfaceWeb = "web"
	SurfaceCLI = "cli"
)

// SigningWriter writes invocation log entries signed wherever the vault's key is at hand and unsigned
// everywhere else, through the one chain every writer shares:
//
//   - A vault process that passes the client's check appends the entry itself, signed; it is then the only
//     writer, and this process writes nothing.
//   - Without one, a vault unlocked in this process signs the entry here, under the same lock.
//   - A vault that is locked without a vault process, unencrypted, or absent has no key to sign with: the
//     entry is written unsigned.
//
// A vault process that is there but cannot take the entry never costs the entry: it is written here
// instead, unsigned unless this process holds the vault unlocked, and the reason comes back as an
// *invokelog.UnsignedError for the caller to warn about.
//
// The retention comes from the vault, never from the configuration file: a vault process applies its own,
// and a writer here applies vault.EffectiveSettings, so one that cannot read settings.age (locked, or
// untrusted) removes no day file.
type SigningWriter struct {
	Logger *invokelog.Logger
	// Vault is the vault the log belongs to; nil where there is none.
	Vault *vault.Vault
	// ProcessSupported says whether this run may ask a vault process at all.
	ProcessSupported bool
}

// Append implements invokelog.Writer.
func (w SigningWriter) Append(f invokelog.Fields) error {
	state := vault.StateAbsent
	if w.Vault != nil {
		if current, err := w.Vault.State(); err == nil {
			state = current
		}
	}
	// An unreadable settings.age reads as the safe settings, which never truncate; the entry is written all
	// the same.
	settings, _ := vault.EffectiveSettings(w.Vault)
	logger := w.Logger.WithRetention(settings.RetentionDays)
	if state != vault.StateLocked && state != vault.StateUnlocked {
		return logger.Append(f)
	}

	var processErr error
	if w.ProcessSupported {
		// A vault whose process cannot even be addressed has none to ask, the same rule a credential read
		// follows (see secret.Resolver).
		if client, err := vaultproc.ProcessClientOf(w.Vault); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), vaultproc.DefaultRequestTimeout)
			err = client.Log(ctx, f)
			cancel()
			if err == nil || invokelog.Flaw(err) != nil {
				return err
			}
			if !errors.Is(err, vaultproc.ErrNotRunning) {
				processErr = err
			}
		}
	}

	if state == vault.StateUnlocked {
		if key, err := w.Vault.LogKey(); err == nil {
			defer key.Clear()
			return logger.WithKey(key).Append(f)
		}
	}
	return appendUnsigned(logger, f, processErr)
}

// appendUnsigned writes f without a check value; processErr is why the vault process did not take it, nil
// where there was none to ask.
func appendUnsigned(logger *invokelog.Logger, f invokelog.Fields, processErr error) error {
	err := logger.Append(f)
	if processErr == nil || err != nil && invokelog.Flaw(err) == nil {
		return err
	}
	if err != nil {
		processErr = fmt.Errorf("%w; %w", processErr, err)
	}
	return &invokelog.UnsignedError{Err: processErr}
}

// Recorder logs the connection changes one surface makes. A nil Recorder logs nothing.
type Recorder struct {
	Writer  invokelog.Writer
	Surface string
	// Session is the invokelog.NewSession ID of the MCP process; it is required by the mcp surface and set
	// on no other.
	Session string
}

// NewRecorder returns the recorder for surface that writes under the vault directory next to the
// configuration file at configPath, signed through v when v is the vault of that directory. processSupported
// says whether a vault process may be asked.
func NewRecorder(surface, configPath string, v *vault.Vault, processSupported bool) *Recorder {
	dir := vault.New(filepath.Dir(configPath)).Dir()
	writer := SigningWriter{Logger: invokelog.New(dir, 0), ProcessSupported: processSupported}
	if v != nil && v.Dir() == dir {
		writer.Vault = v
	}
	return &Recorder{Writer: writer, Surface: surface}
}

// Record appends one entry per connection that differs between before and after, in the order of
// config.ChangedConnections. Call it only after the change was committed to the configuration file. A
// failure never undoes the change: it is returned for the caller to show as a warning, and an unwritable
// entry or an invalid connection name does not keep the remaining entries from being written. The error
// never carries a connection name.
func (r *Recorder) Record(before, after *config.Config) error {
	if r == nil || r.Writer == nil {
		return nil
	}
	var invalid, failed, flaw error
	for _, change := range Changes(before, after) {
		fields := invokelog.Fields{
			Path: r.Surface, Operation: operationOf(change.Kind), Connection: change.Name,
			ConnectionID: connectionID(before, after, change), Effect: change.Kind, Result: "success",
		}
		if err := fields.Validate(); err != nil {
			invalid = errors.New("a connection name could not be logged: " + err.Error())
			continue
		}
		if err := r.Writer.Append(fields); err != nil {
			if found := invokelog.Flaw(err); found != nil {
				flaw = found
			} else {
				failed = err
			}
		}
	}
	switch {
	case failed != nil:
		return fmt.Errorf("the change was saved, but the log entry could not be written: %w", failed)
	case invalid != nil:
		return fmt.Errorf("the change was saved, but %w", invalid)
	case flaw != nil:
		return fmt.Errorf("the change was saved and logged, but %w", flaw)
	}
	return nil
}

// RecordRename appends the entry of the connection with the config id id that was renamed from old to name,
// one entry and never a delete and a create. Call it only after the rename was committed to the configuration
// file; a failure is returned the way Record returns one.
func (r *Recorder) RecordRename(old, name, id string) error {
	if r == nil || r.Writer == nil {
		return nil
	}
	fields := invokelog.Fields{
		Path: r.Surface, Operation: invokelog.OperationConnectionRename, Connection: name, ConnectionID: id,
		FormerConnection: old, Effect: "update", Result: "success",
	}
	if err := fields.Validate(); err != nil {
		return errors.New("the rename was saved, but it could not be logged: " + err.Error())
	}
	err := r.Writer.Append(fields)
	if flaw := invokelog.Flaw(err); flaw != nil {
		return fmt.Errorf("the rename was saved and logged, but %w", flaw)
	}
	if err != nil {
		return fmt.Errorf("the rename was saved, but the log entry could not be written: %w", err)
	}
	return nil
}

// connectionID is the config id of the connection change names: as after holds it, or as before held a
// deleted one.
func connectionID(before, after *config.Config, change config.ConnectionChange) string {
	cfg := after
	if change.Kind == config.ConnectionDeleted {
		cfg = before
	}
	if cfg == nil {
		return ""
	}
	return cfg.Connections[change.Name].ID
}

func operationOf(kind string) string {
	switch kind {
	case config.ConnectionCreated:
		return invokelog.OperationConnectionCreate
	case config.ConnectionDeleted:
		return invokelog.OperationConnectionDelete
	}
	return invokelog.OperationConnectionChange
}

// Changes lists the connections that changed between before and after: those whose entry differs (see
// config.ChangedConnections) and, besides, every remaining connection of after that reads a vault credential
// and whose approval scope, as approval.VaultScopes derives it, differs from the one in before or is new
// there. The second kind is a connection whose own entry stayed as it was while a service, a credential, or
// a payload credential it uses changed what an approval of it covers; it is listed as changed. A connection
// whose scope merely drops out of the vault scopes (its credential leaves the vault) opens nothing and is
// not listed. Where a scope cannot be derived, only the entry comparison counts. The result is sorted by
// name.
func Changes(before, after *config.Config) []config.ConnectionChange {
	changes := config.ChangedConnections(before, after)
	newScopes, err := approval.VaultScopes(after)
	if err != nil {
		return changes
	}
	oldScopes, err := approval.VaultScopes(before)
	if err != nil {
		oldScopes = nil
	}
	listed := make(map[string]bool, len(changes))
	for _, change := range changes {
		listed[change.Name] = true
	}
	old := make(map[string]string, len(oldScopes))
	for _, scope := range oldScopes {
		old[scope.Connection] = vault.Fingerprint(scope, "")
	}
	for _, scope := range newScopes {
		if listed[scope.Connection] {
			continue
		}
		if fingerprint, ok := old[scope.Connection]; !ok || fingerprint != vault.Fingerprint(scope, "") {
			changes = append(changes, config.ConnectionChange{Name: scope.Connection, Kind: config.ConnectionChanged})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Name < changes[j].Name })
	return changes
}

// RecordTargetChoice appends the entry of one read of a connection's provider to choose targets: operation
// is invokelog.TargetListOperation(kind) or invokelog.OperationTargetResolve, result "success" or the code of
// the failure. It carries the surface and the connection only, never a target, a name, or a search text. A
// failure is returned the way Record returns one; it never changes what the read returned.
func (r *Recorder) RecordTargetChoice(operation, connection, connectionID, result string) error {
	return r.recordRead("target choice", operation, connection, connectionID, result)
}

// RecordConnectionTest appends the entry of one connection test, result "success" or the code of the failure.
// It carries the surface and the connection only. A failure is returned the way Record returns one; it never
// changes what the test found.
func (r *Recorder) RecordConnectionTest(connection, connectionID, result string) error {
	return r.recordRead("connection test", invokelog.OperationConnectionTest, connection, connectionID, result)
}

// recordRead appends the entry of a read of a provider; what names the read in a failure.
func (r *Recorder) recordRead(what, operation, connection, connectionID, result string) error {
	if r == nil || r.Writer == nil {
		return nil
	}
	fields := invokelog.Fields{
		Path: r.Surface, Operation: operation, Connection: connection, ConnectionID: connectionID,
		Effect: "read", Result: result,
	}
	if err := fields.Validate(); err != nil {
		return errors.New("the " + what + " could not be logged: " + err.Error())
	}
	err := r.Writer.Append(fields)
	if flaw := invokelog.Flaw(err); flaw != nil {
		return fmt.Errorf("the %s was logged, but %w", what, flaw)
	}
	if err != nil {
		return fmt.Errorf("the %s could not be logged: %w", what, err)
	}
	return nil
}

// RecordConsent appends the entry of a consent given (invokelog.OperationConsentGrant) or revoked
// (invokelog.OperationConsentRevoke) for the credential of a connection: result is "success", or for a
// revocation invokelog.RevokeUnconfirmed. It carries the surface and the connection only, never a value of
// the credential. A failure is returned the way Record returns one; it never undoes the consent.
func (r *Recorder) RecordConsent(operation, connection, connectionID, result string) error {
	if r == nil || r.Writer == nil {
		return nil
	}
	effect := "update"
	if operation == invokelog.OperationConsentRevoke {
		effect = "delete"
	}
	fields := invokelog.Fields{
		Path: r.Surface, Operation: operation, Connection: connection, ConnectionID: connectionID,
		Effect: effect, Result: result,
	}
	if err := fields.Validate(); err != nil {
		return errors.New("the consent was changed, but it could not be logged: " + err.Error())
	}
	err := r.Writer.Append(fields)
	if flaw := invokelog.Flaw(err); flaw != nil {
		return fmt.Errorf("the consent change was logged, but %w", flaw)
	}
	if err != nil {
		return fmt.Errorf("the consent was changed, but the log entry could not be written: %w", err)
	}
	return nil
}

// RecordRequest appends one entry of a tool request event, operation being one of the
// invokelog.OperationRequest* constants, for each of tools: the connection, its id, and the tool ID or
// prefix, and never the requester's reason. An entry that cannot be written does not keep the remaining
// ones from being written. A failure is returned the way Record returns one; it never undoes the event.
func (r *Recorder) RecordRequest(operation, connection, connectionID string, tools []string) error {
	if r == nil || r.Writer == nil {
		return nil
	}
	var invalid, failed, flaw error
	for _, tool := range tools {
		fields := invokelog.Fields{
			Path: r.Surface, Operation: operation, Connection: connection, ConnectionID: connectionID,
			Tool: tool, Effect: invokelog.RequestEffect(operation), Result: "success", Session: r.Session,
		}
		if err := fields.Validate(); err != nil {
			invalid = errors.New("a tool request event could not be logged: " + err.Error())
			continue
		}
		if err := r.Writer.Append(fields); err != nil {
			if found := invokelog.Flaw(err); found != nil {
				flaw = found
			} else {
				failed = err
			}
		}
	}
	switch {
	case failed != nil:
		return fmt.Errorf("the tool request event could not be written: %w", failed)
	case invalid != nil:
		return invalid
	case flaw != nil:
		return fmt.Errorf("the tool request event was logged, but %w", flaw)
	}
	return nil
}

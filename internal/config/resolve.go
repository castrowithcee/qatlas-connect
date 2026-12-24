package config

import "fmt"

// Resolved is the fully dereferenced access context of one connection.
//
// Credential is the name of the credential entry, Secrets the entry itself: its type and, for type env,
// the variable names. Both are needed to resolve a secret, and neither is a secret. Nothing here reads a
// value; that happens later, in package secret, and only for the role a provider actually needs.
type Resolved struct {
	Name string
	// ID is the connection's config id, empty for a connection that has none yet.
	ID       string
	Provider string
	BaseURL  string
	// Addresses are the addresses of the service besides BaseURL (see Address).
	Addresses []ServiceAddress
	// CACertificates is the service's CA certificates as PEM text (see ParseCACertificates).
	CACertificates string
	Options        map[string]string
	Target         string
	Targets        []string
	// Exclude is the connection's exclusions; read through provider.ExcludesOf, never part of the targets.
	Exclude    []string
	Service    string
	Credential string
	Secrets    Credential
	Effects    []Effect
	// Tools is the connection's tools list: nil when it has none, an empty list when it offers no tool.
	Tools []string
	// TemporaryTools are the connection's temporary tools, expired ones included; they serve the approval scope.
	// RunningTools are those that run for this call, set by Config.ApplyRunningTools alone.
	TemporaryTools []TemporaryRelease
	RunningTools   []string
	// Paths is the connection's paths list as configured, nil when it applies in every project.
	Paths []string
	// Files is the local directories the connection releases, as configured; empty grants no file access.
	Files Files
	// ForwardSecrets is the forward credentials the connection releases as reference arguments.
	ForwardSecrets []string
	// Forward holds the entries of those forward credentials, keyed by name. They name fields, never values.
	Forward map[string]Credential
	// TokenScopes is what Config.TokenScopes gives for the connection: nil unless its credential issues
	// access tokens. Those of temporary tools are added by Config.ApplyRunningTools.
	TokenScopes []string
	// Disabled is set while the connection is switched off.
	Disabled bool
	// ActiveUntil is the limit as Connection.ActiveUntilCanonical gives it, empty when there is none.
	ActiveUntil string
	// ServiceAccount is the service account the connection's token credential impersonates, empty for none.
	ServiceAccount string
	// Identifiers is the roles of the provider that are only user identifiers (see SecretRole.Identifier).
	Identifiers []string
	// SecretRoles is every role the provider declares, optional ones included.
	SecretRoles []string
	// TargetsOutdated is set for a connection marked TargetsOutdated (see HoldOutdatedTargets).
	TargetsOutdated bool
	// FormerTarget, FormerTargets and FormerExclude hold the stored values of such a connection. They serve the
	// approval scope alone (secret.ScopeOf); no provider reads them and none is given them.
	FormerTarget                 string
	FormerTargets, FormerExclude []string
}

// HoldOutdatedTargets empties Target, Targets and Exclude of a connection marked TargetsOutdated, whose stored
// values keep a former meaning, so no provider sees them; the values move to the Former fields, which keep the
// approval of the connection matching. Any other connection is left as it is.
func (r *Resolved) HoldOutdatedTargets(conn Connection) {
	if !conn.TargetsOutdated {
		return
	}
	r.TargetsOutdated = true
	r.FormerTarget, r.FormerTargets, r.FormerExclude = r.Target, r.Targets, r.Exclude
	r.Target, r.Targets, r.Exclude = "", nil, nil
}

// ToolsList returns a copy of the connection's tools list that keeps a missing list, nil, apart from an
// empty one.
func (c Connection) ToolsList() []string {
	if c.Tools == nil {
		return nil
	}
	return append(make([]string, 0, len(c.Tools)), c.Tools...)
}

// SelectionError reports that no single connection could be determined for a domain. It is a usage
// problem, not a runtime failure.
type SelectionError struct {
	Domain string
	Name   string // set when an explicitly requested connection does not exist
}

func (e *SelectionError) Error() string {
	if e.Name != "" {
		return fmt.Sprintf("unknown connection %q", e.Name)
	}
	return fmt.Sprintf("no connection selected for domain %q: pass --connection or set defaults.connections.%s",
		e.Domain, e.Domain)
}

// ForwardCredentials returns the entries of the forward credentials conn releases, keyed by name, or nil when
// it releases none. The entries name fields, never values.
func (c *Config) ForwardCredentials(conn Connection) map[string]Credential {
	var forward map[string]Credential
	for _, ref := range conn.ForwardSecrets {
		if entry, ok := c.Credentials[ref]; ok && entry.Forward {
			if forward == nil {
				forward = map[string]Credential{}
			}
			entry.Fields = append([]string(nil), entry.Fields...)
			forward[ref] = entry
		}
	}
	return forward
}

// ServiceFields returns the part of a Resolved that comes from the service alone.
func (c *Config) ServiceFields(service Service) Resolved {
	return Resolved{
		Provider: service.Provider, BaseURL: c.ServiceBaseURL(service), Addresses: c.ServiceAddresses(service),
		CACertificates: service.CACertificates, Options: service.Options,
	}
}

// Resolve returns the connection to use for a domain. An explicitly requested name wins; otherwise the
// domain default decides. Resolution is purely local and never contacts a provider. A faulty connection is a
// *FaultyConnectionError, so no caller reaches a provider or a secret with it.
func (c *Config) Resolve(name, domain string) (*Resolved, error) {
	resolved, err := c.ResolveForApproval(name, domain)
	if err == nil && c.Faulty(resolved.Name) {
		return nil, &FaultyConnectionError{Name: resolved.Name, Problems: c.ConnectionFaults(resolved.Name)}
	}
	return resolved, err
}

// ResolveForApproval is Resolve for a caller that judges the connection itself, such as one that compares what
// an approval covers: it also returns a faulty connection, which must never reach a provider or a secret.
func (c *Config) ResolveForApproval(name, domain string) (*Resolved, error) {
	if name == "" {
		name = c.Defaults.Connections[domain]
	}
	if name == "" {
		return nil, &SelectionError{Domain: domain}
	}

	conn, ok := c.Connections[name]
	if !ok {
		return nil, &SelectionError{Domain: domain, Name: name}
	}
	// Validate guarantees both references exist.
	service := c.Services[conn.Service]
	cred := c.Credentials[conn.Credential]

	resolved := c.ServiceFields(service)
	resolved.Name, resolved.ID = name, conn.ID
	resolved.Target, resolved.Targets = conn.Target, append([]string(nil), conn.Targets...)
	resolved.Exclude = conn.ExcludeValues()
	resolved.Service, resolved.Credential, resolved.Secrets = conn.Service, conn.Credential, cred
	resolved.Effects, resolved.Tools = c.ConnectionEffects(name), conn.ToolsList()
	resolved.TemporaryTools = c.temporaryReleases(name)
	resolved.Paths, resolved.Files = append([]string(nil), conn.Paths...), conn.Files.Clone()
	resolved.ForwardSecrets = append([]string(nil), conn.ForwardSecrets...)
	resolved.Forward, resolved.TokenScopes = c.ForwardCredentials(conn), c.tokenScopes(name, nil)
	resolved.Disabled, resolved.ActiveUntil = conn.Disabled, conn.ActiveUntilCanonical()
	resolved.ServiceAccount = conn.ServiceAccount
	resolved.Identifiers = c.IdentifierRoles(service.Provider)
	resolved.SecretRoles = c.ProviderSecretRoles(service.Provider)
	resolved.HoldOutdatedTargets(conn)
	return &resolved, nil
}

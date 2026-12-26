package vault

import (
	"cmp"
	"crypto/subtle"
	"errors"
	"slices"
	"strings"
	"time"

	kitapproval "github.com/castrowithcee/qatlas-kit/approval"
)

// ErrApprovalRequired reports a connection whose current scope the encrypted vault has not approved for the
// credential it reads: it was never approved, or something security relevant about it changed since, its
// endpoint or another address of its service, its permissions, its targets, its tools list, its temporary tools, its paths, its local file directories, or the credential entry itself. The
// secret is not handed out until a person approves the connection as it is now.
var ErrApprovalRequired = errors.New("the connection is not approved to read its vault credential")

// Scope is the security relevant cut of one connection, the part an approval is given for. It is built from
// the configuration, which the vault does not trust: an approval only holds as long as the scope a caller
// presents is exactly the one a person approved, together with the credential entry that existed then. It
// never holds a secret.
type Scope struct {
	// Connection is the name of the connection; approvals are kept per connection.
	Connection string `json:"connection"`
	// Credential is the name of the vault credential the connection reads.
	Credential string `json:"credential"`
	// Provider is the provider the connection's service belongs to.
	Provider string `json:"provider"`
	// Origin is the effective endpoint of the connection's service, its base URL or its provider's default.
	Origin string `json:"origin"`
	// Effects are what the connection offers: its effects with the provider's defaults applied, or, with a
	// tools list, the effects derived from the listed tools. The JSON name is the one of earlier versions, so
	// an approval keeps its fingerprint.
	Effects []string `json:"permissions"`
	// Targets are the connection's target or targets.
	Targets []string `json:"targets"`
	// Tools is the connection's tools list. Nil means it has none, so every tool of its effects is offered;
	// an empty list offers none. The two are different scopes.
	Tools []string `json:"tools"`
	// Exclude are the target objects the connection takes out of what its targets and the credential reach,
	// as configured; none excludes nothing. Dropping one widens the connection, so a change of the list
	// needs approval too. A scope without them keeps the fingerprint it had before they existed.
	Exclude []string `json:"exclude,omitempty"`
	// Paths are the directories the connection is bound to, as configured; none means every project. A
	// connection bound to other projects reaches other data, so a change of its paths needs approval too.
	Paths []string `json:"paths,omitempty"`
	// FilesRead and FilesWrite are the local directories the connection releases to tools that read or
	// write local files, as configured; none means no local file access. A release reaches local data, so
	// a change of either list needs approval too. A scope without them keeps the fingerprint it had before
	// they existed.
	FilesRead  []string `json:"files_read,omitempty"`
	FilesWrite []string `json:"files_write,omitempty"`
	// Forward are the forward credentials the connection releases to its tools as references, each with the
	// field names it releases, as configured; none releases none. A release hands a secret to a third party,
	// so a change of the list, or of the fields of a listed credential, needs approval too. A scope without
	// them keeps the fingerprint it had before they existed.
	Forward []ForwardSecret `json:"forward,omitempty"`
	// Disabled is set while the connection is switched off. Switching it on again is an enlargement of what
	// the credential reaches, so it needs approval. An active connection leaves it unset and keeps the
	// fingerprint it had before the state existed.
	Disabled bool `json:"disabled,omitempty"`
	// ActiveUntil is the instant the connection stops being active, as RFC 3339 in UTC; empty without a
	// limit. Lengthening or lifting the limit widens what the credential reaches over time, so a change needs
	// approval. A connection without a limit keeps the fingerprint it had before the limit existed.
	ActiveUntil string `json:"active_until,omitempty"`
	// ServiceAccount is the service account the connection's token credential impersonates, empty for none.
	// It decides what the credential's tokens may do, so a change needs approval. A connection that names none
	// keeps the fingerprint it had before the field existed.
	ServiceAccount string `json:"service_account,omitempty"`
	// CACertificates are the SHA-256 digests of the CA certificates the connection's service is trusted with
	// besides the operating system's. A secret is sent under that trust, so a change needs approval. A
	// service without them keeps the fingerprint it had before they existed.
	CACertificates []string `json:"ca_certificates,omitempty"`
	// Addresses are the addresses of the connection's service besides Origin, each with its purpose. A secret is
	// sent there too, so any change needs approval. A service without them keeps the fingerprint it had before
	// they existed.
	Addresses []ServiceAddress `json:"addresses,omitempty"`
	// TemporaryTools are the tools the connection offers until an instant each, on top of Effects and Tools,
	// expired ones included, so an end that passes changes no fingerprint. Any change of the list needs approval.
	// A connection without them keeps the fingerprint it had before they existed.
	TemporaryTools []TemporaryTool `json:"temporary_tools,omitempty"`
}

// TemporaryTool is one temporary tool of a connection: the tool ID or prefix, its end as RFC 3339 in UTC or as
// configured where it does not read, and the effects of the tools it covers.
type TemporaryTool struct {
	Tool    string   `json:"tool"`
	Until   string   `json:"until"`
	Effects []string `json:"effects,omitempty"`
}

// ForwardSecret is one forward credential a connection releases: its name and the names of the fields whose
// values a tool may pass on. It never holds a value.
type ForwardSecret struct {
	Name   string   `json:"name"`
	Fields []string `json:"fields"`
}

// Releases reports whether the connection s describes may read role of credential: any role of its own
// credential, or a role that is one of the fields of a forward credential it releases.
func (s Scope) Releases(credential, role string) bool {
	if credential == s.Credential {
		return true
	}
	for _, forward := range s.Forward {
		if forward.Name == credential {
			return slices.Contains(forward.Fields, role)
		}
	}
	return false
}

// Normalized returns s with every list whose order carries no meaning sorted, and an absent permissions or
// targets list made empty, since both mean the same. Tools keeps nil apart from empty; an empty paths list
// becomes nil, since both mean every project.
func (s Scope) Normalized() Scope {
	sorted := func(values []string) []string {
		out := append(make([]string, 0, len(values)), values...)
		slices.Sort(out)
		return out
	}
	s.Effects = sorted(s.Effects)
	s.Targets = sorted(s.Targets)
	if s.Tools != nil {
		s.Tools = sorted(s.Tools)
	}
	if len(s.Paths) > 0 {
		s.Paths = sorted(s.Paths)
	} else {
		s.Paths = nil
	}
	s.Exclude = sortedOrNil(s.Exclude)
	s.FilesRead = sortedOrNil(s.FilesRead)
	s.FilesWrite = sortedOrNil(s.FilesWrite)
	s.CACertificates = sortedOrNil(s.CACertificates)
	s.Forward = normalizedForward(s.Forward)
	s.Addresses = normalizedAddresses(s.Addresses)
	s.TemporaryTools = normalizedTemporary(s.TemporaryTools)
	return s
}

// normalizedForward returns a copy of forward sorted by name with every field list sorted, or nil for an
// empty list, since both release nothing.
func normalizedForward(forward []ForwardSecret) []ForwardSecret {
	if len(forward) == 0 {
		return nil
	}
	out := make([]ForwardSecret, len(forward))
	for i, entry := range forward {
		out[i] = ForwardSecret{Name: entry.Name, Fields: append(make([]string, 0, len(entry.Fields)), entry.Fields...)}
		slices.Sort(out[i].Fields)
	}
	slices.SortFunc(out, func(a, b ForwardSecret) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// normalizedTemporary returns a copy of tools sorted by tool and end with every effects list sorted, or nil for an
// empty list.
func normalizedTemporary(tools []TemporaryTool) []TemporaryTool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]TemporaryTool, len(tools))
	for i, entry := range tools {
		out[i] = TemporaryTool{Tool: entry.Tool, Until: entry.Until, Effects: sortedOrNil(entry.Effects)}
	}
	slices.SortFunc(out, func(a, b TemporaryTool) int {
		return cmp.Or(strings.Compare(a.Tool, b.Tool), strings.Compare(a.Until, b.Until))
	})
	return out
}

// sortedOrNil returns a sorted copy of values, or nil for an empty list, since both release nothing.
func sortedOrNil(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := append([]string(nil), values...)
	slices.Sort(out)
	return out
}

// fingerprintLabel separates a connection fingerprint from any other use of the same hash.
const fingerprintLabel = "qatlas-connect connection approval v1\x00"

// Fingerprint returns the fingerprint of scope for the credential entry credentialID, the random id the vault
// keeps for that entry: a credential deleted and stored again under the same name gets a new id, and with it
// a new fingerprint. It is deterministic: lists whose order does not matter are sorted first. The connection
// name is not part of it; approvals are looked up by that name instead.
// The canonical form is approvalState.
func Fingerprint(scope Scope, credentialID string) string {
	return fingerprintWith(fingerprintLabel, scope, credentialID)
}

// FingerprintMatches reports, in constant time, whether stored is the approved fingerprint of scope for
// credentialID.
func FingerprintMatches(stored string, scope Scope, credentialID string) bool {
	return subtle.ConstantTimeCompare([]byte(stored), []byte(Fingerprint(scope, credentialID))) == 1
}

// approvalState is the canonical form of an approved state, the one the fingerprint covers and the approvals
// file holds. The field order and the JSON names are part of every fingerprint. A field added later is added
// with omitempty, so every connection that leaves it empty keeps the fingerprint it was approved with.
type approvalState struct {
	CredentialID string   `json:"credential_id"`
	Credential   string   `json:"credential"`
	Provider     string   `json:"provider"`
	Origin       string   `json:"origin"`
	Effects      []string `json:"permissions"`
	Targets      []string `json:"targets"`
	Tools        []string `json:"tools"`
	Exclude      []string `json:"exclude,omitempty"`
	Paths        []string `json:"paths,omitempty"`
	FilesRead    []string `json:"files_read,omitempty"`
	FilesWrite   []string `json:"files_write,omitempty"`
	// Forward holds the forward credentials with their fields: a change of either changes the fingerprint.
	Forward        []ForwardSecret `json:"forward,omitempty"`
	Disabled       bool            `json:"disabled,omitempty"`
	ActiveUntil    string          `json:"active_until,omitempty"`
	ServiceAccount string          `json:"service_account,omitempty"`
	CACertificates []string        `json:"ca_certificates,omitempty"`
	// Addresses holds each address with its purpose, so neither passes for another.
	Addresses      []ServiceAddress `json:"addresses,omitempty"`
	TemporaryTools []TemporaryTool  `json:"temporary_tools,omitempty"`
}

// stateOf returns the canonical state of scope for the credential entry credentialID.
func stateOf(scope Scope, credentialID string) approvalState {
	n := scope.Normalized()
	return approvalState{credentialID, n.Credential, n.Provider, n.Origin, n.Effects, n.Targets, n.Tools, n.Exclude,
		n.Paths, n.FilesRead, n.FilesWrite, n.Forward, n.Disabled, n.ActiveUntil, n.ServiceAccount, n.CACertificates,
		n.Addresses, n.TemporaryTools}
}

// scope returns the scope of s for the connection it is approved under.
func (s approvalState) scope(connection string) Scope {
	return Scope{Connection: connection, Credential: s.Credential, Provider: s.Provider, Origin: s.Origin,
		Effects: s.Effects, Targets: s.Targets, Tools: s.Tools, Exclude: s.Exclude, Paths: s.Paths,
		FilesRead: s.FilesRead, FilesWrite: s.FilesWrite, Forward: s.Forward, Disabled: s.Disabled,
		ActiveUntil: s.ActiveUntil, ServiceAccount: s.ServiceAccount, CACertificates: s.CACertificates,
		Addresses: s.Addresses, TemporaryTools: s.TemporaryTools}
}

func fingerprintWith(label string, scope Scope, credentialID string) string {
	fingerprint, err := kitapproval.Fingerprint(label, stateOf(scope, credentialID))
	if err != nil {
		// Marshalling strings and string slices cannot fail.
		panic("vault: cannot encode a connection scope: " + err.Error())
	}
	return fingerprint
}

// Approval is what the vault keeps for one approved connection: the fingerprint an access must match, and the
// scope and the credential entry it was given for, so a change can be shown field by field. It never holds a
// secret. ConnectionID is the config id of the connection, recorded when it is approved (see
// ApproveConnections) and by a rename (see CarryApproval), so an approval or a copy left behind by a rename
// that did not finish names the connection it belongs to. An approval from before the id was recorded has
// none. It is no trust anchor and no part of the fingerprint, and an older build ignores it.
type Approval struct {
	Fingerprint  string    `json:"fingerprint"`
	Scope        Scope     `json:"scope"`
	CredentialID string    `json:"credential_id"`
	Approved     time.Time `json:"approved"`
	ConnectionID string    `json:"connection_id,omitempty"`
}

// Bindings is what a vault process needs to check an access without the document: the entry id of every
// credential, by name, and the approved fingerprint of every connection, by name. It holds no secret.
type Bindings struct {
	IDs       map[string]string `json:"ids"`
	Approvals map[string]string `json:"approvals"`
}

// Allows reports whether scope may read credential: the credential is the one scope names or one of its
// forward credentials, the vault holds an entry for it, and the connection's approval matches the scope and
// the entry of the credential the connection itself reads. It is the one check the vault process and a vault
// unlocked in this process both make. For a forward credential it does not look at a role: AllowsRole does.
func (b Bindings) Allows(scope Scope, credential string) bool {
	if b.IDs[credential] == "" || credential != scope.Credential && !scope.releasesForward(credential) {
		return false
	}
	own := b.IDs[scope.Credential]
	approved := b.Approvals[scope.Connection]
	return own != "" && approved != "" && FingerprintMatches(approved, scope, own)
}

// AllowsRole is Allows for one role: a forward credential hands out only the fields its approval names.
func (b Bindings) AllowsRole(scope Scope, credential, role string) bool {
	return scope.Releases(credential, role) && b.Allows(scope, credential)
}

// releasesForward reports whether credential is one of the forward credentials s lists.
func (s Scope) releasesForward(credential string) bool {
	for _, forward := range s.Forward {
		if forward.Name == credential {
			return true
		}
	}
	return false
}

// bindings derives the Bindings of a document and the approvals given for it.
func (d *document) bindings(approvals map[string]Approval) Bindings {
	b := Bindings{IDs: d.ids(), Approvals: map[string]string{}}
	for name, approval := range approvals {
		b.Approvals[name] = approval.Fingerprint
	}
	return b
}

// unlockedDocument returns the document of an encrypted vault unlocked in this process. Approvals exist only
// there: a vault without a passphrase has none, and a locked one cannot be read.
func (v *Vault) unlockedDocument() (*document, error) {
	if _, err := v.identity(); err != nil {
		return nil, err
	}
	return v.load()
}

// Bindings returns the bindings of the vault unlocked in this process, for a vault process to check accesses
// with.
func (v *Vault) Bindings() (Bindings, error) {
	doc, approvals, err := v.unlockedApprovals()
	if err != nil {
		return Bindings{}, err
	}
	return doc.bindings(approvals), nil
}

// Approvals returns a copy of every approval the vault unlocked in this process holds, by connection name.
func (v *Vault) Approvals() (map[string]Approval, error) {
	_, approvals, err := v.unlockedApprovals()
	return approvals, err
}

// CredentialID returns the entry id of credential in the vault unlocked in this process, and whether the
// vault holds an entry for it at all.
func (v *Vault) CredentialID(credential string) (string, bool, error) {
	doc, err := v.unlockedDocument()
	if err != nil {
		return "", false, err
	}
	entry, ok := doc.byName(credential)
	return entry.ID, ok && entry.ID != "", nil
}

// CredentialIDs returns what CredentialID does for every credential the vault holds an entry with an id for.
func (v *Vault) CredentialIDs() (map[string]string, error) {
	doc, err := v.unlockedDocument()
	if err != nil {
		return nil, err
	}
	ids := make(map[string]string, len(doc.Entries))
	for _, entry := range doc.Entries {
		if entry.ID != "" {
			ids[entry.Name] = entry.ID
		}
	}
	return ids, nil
}

// CheckApproval reports whether scope may read its credential from the vault unlocked in this process: nil
// when it may, or when the vault holds no entry for the credential at all, so there is nothing to hand out;
// ErrApprovalRequired otherwise. It fails with ErrNotUnlocked or ErrNotEncrypted where there are no approvals
// to check against.
func (v *Vault) CheckApproval(scope Scope) error {
	return v.CheckApprovalFor(scope, scope.Credential)
}

// CheckApprovalFor is CheckApproval for credential, which is the credential scope names or one of the forward
// credentials it releases.
func (v *Vault) CheckApprovalFor(scope Scope, credential string) error {
	doc, approvals, err := v.unlockedApprovals()
	if err != nil {
		return err
	}
	if _, ok := doc.byName(credential); !ok {
		return nil
	}
	if !doc.bindings(approvals).Allows(scope, credential) {
		return ErrApprovalRequired
	}
	return nil
}

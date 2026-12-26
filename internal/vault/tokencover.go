package vault

import (
	"path/filepath"
	"slices"
	"sort"
	"time"

	kitapproval "github.com/castrowithcee/qatlas-kit/approval"
	"github.com/castrowithcee/qatlas-kit/projectpath"
)

// The kinds of an open connection change.
const (
	ChangeCreate = "create"
	ChangeUpdate = "update"
	ChangeDelete = "delete"
)

// The gaps an agent token can leave in a change: the fields of a connection no model covers, and two
// reasons that are no field. None ever holds a value, only the name of what is missing.
const (
	GapService    = "service"
	GapCredential = "credential"
	GapEffects    = "effects"
	GapTools      = "tools"
	GapTargets    = "targets"
	GapExclude    = "exclude"
	GapPaths      = "paths"
	GapFiles      = "files"
	GapForward    = "forward"
	// GapServiceAccount marks a change whose impersonated service account differs from the model's: like the
	// credential, it decides whose rights the tokens carry, so only the very same one is covered.
	GapServiceAccount = "service account"
	// GapState marks a switch of a connection from disabled to active, which no token covers.
	GapState = "state"
	// GapActiveUntil marks a change that sets, lengthens or lifts a connection's active_until limit, which
	// no token covers. Only a shorter limit than the approved one is left to the model.
	GapActiveUntil = "active until"
	// GapVorbild marks a change to a connection that is itself the model of an agent token, which no
	// token may change or delete.
	GapVorbild = "vorbild"
	// GapNoVorbild marks a change the token has no usable model for at all: each is renamed, deleted,
	// not approved, or reads a credential stored anew since.
	GapNoVorbild = "no-vorbild"
)

// TokenChange is one open connection change an agent token was asked to approve, and what came of it. It
// never holds a secret.
type TokenChange struct {
	Connection string `json:"connection"`
	// Kind is ChangeCreate, ChangeUpdate, or ChangeDelete.
	Kind     string `json:"kind"`
	Approved bool   `json:"approved"`
	// Gaps names what no model covers, empty for an approved change; see the Gap constants.
	Gaps []string `json:"gaps,omitempty"`
}

// TokenApproval is what ApproveWithTokenConnections did.
type TokenApproval struct {
	// Token is the name of the token presented, empty when it matched none.
	Token string `json:"token,omitempty"`
	// Changes lists every open change considered, sorted by connection.
	Changes []TokenChange `json:"changes,omitempty"`
	// Lapsed names the model connections of the token that cover nothing now, sorted.
	Lapsed []string `json:"lapsed,omitempty"`
	// NotOpen names the connections asked for that have no open change, sorted.
	NotOpen []string `json:"not_open,omitempty"`
}

// model is one usable model connection of a token: its name and the approval that is its ceiling.
type model struct {
	name     string
	approval Approval
}

// ApproveWithTokenConnections approves, in the vault unlocked in this process, every open connection change
// the agent token value covers, and writes the vault once. current holds the scope of every connection as configured
// now that reads a vault credential; one whose credential the vault holds no entry for has nothing to
// approve. A connection without an approval is a change of kind create, one whose approval no longer matches
// is an update, and an approval without a connection in current is a delete, which removes the approval.
// only, when not empty, limits the changes to the connections it names.
//
// A change is covered when a model V of the token, as V is approved, not as it may be configured now, has
// the same service (provider and addresses) and the same credential entry, and the change stays inside V:
// its effects a subset of V's; its tools a subset of V's tools list, where V has one, and none of
// listedOnly, where V has none; its targets among V's, where V has any; its paths inside V's, where V is bound to any; its local file directories, per
// direction, inside V's of that direction, and none where V has none; its forward credentials a subset of
// V's, each with the same fields. A delete is covered when the
// approval it removes was. A model counts only while it is a connection in current and its approval still
// reads the credential entry it was given for and is neither disabled nor past its active_until at now. A
// change to a connection that is the model of any token is never covered. A change from disabled to active
// is never covered, nor is one that sets, lengthens or lifts the active_until limit or gives a temporary tool more
// than the connection's own approval does (see GapTemporaryTools). A change partly outside stays open whole.
//
// It fails with ErrTokenUnknown for a value that matches no token, and with ErrTokenExpired for an expired
// one, in which case the returned approval names it; nothing is written then.
//
// connectionIDs holds the config id of each connection by name, which an approval records, as
// ApproveConnections does. listedOnly holds the IDs of the tools a connection offers only when its tools list
// names them, whatever its effects; the vault knows no provider, so the caller takes them from the providers'
// metadata.
func (v *Vault) ApproveWithTokenConnections(value string, current []Scope, connectionIDs map[string]string,
	listedOnly, only []string, now time.Time) (TokenApproval, error) {
	var result TokenApproval
	// The token is checked and the changes are decided on the entries as they are on disk under the write lock
	// and on the approvals and tokens as no other change of them can alter before this one is written, so
	// nothing another process stored meanwhile is lost or decided on from an older state, a revocation included.
	err := v.changeApprovals(func(approvals map[string]Approval) error {
		token, tokens, err := v.presentedToken(value, now)
		result.Token = token.Name
		if err != nil {
			return err
		}
		var covered []kitapproval.Item
		var deleted []string
		_, _, err = v.update(func(doc *document) (bool, error) {
			result, covered, deleted = approveWithToken(doc.ids(), approvals, token, tokens, current, connectionIDs,
				listedOnly, only, now)
			return len(covered) > 0, nil
		})
		if err != nil || len(covered) == 0 && len(deleted) == 0 {
			return err
		}
		return v.writeCovered(token, covered, deleted)
	})
	if err != nil {
		return TokenApproval{Token: result.Token}, err
	}
	return result, nil
}

// presentedToken returns the token whose value is value and every token the vault holds now. An expired one
// comes with ErrTokenExpired. It runs within changeApprovals.
func (v *Vault) presentedToken(value string, now time.Time) (Token, []Token, error) {
	tokens, err := v.loadTokens()
	if err != nil {
		return Token{}, nil, err
	}
	token, ok := matchToken(tokens, value)
	if !ok {
		return Token{}, nil, ErrTokenUnknown
	}
	if token.Expired(now) {
		return token, nil, ErrTokenExpired
	}
	return token, tokens, nil
}

// approveWithToken decides every change of ApproveWithTokenConnections on the entry ids and the approvals of
// the vault, and returns the states the token covers approving and the connections whose approval it covers
// removing.
func approveWithToken(ids map[string]string, approvals map[string]Approval, token Token, tokens []Token,
	current []Scope, connectionIDs map[string]string, listedOnly, only []string, now time.Time) (TokenApproval,
	[]kitapproval.Item, []string) {
	result := TokenApproval{Token: token.Name}
	configured := map[string]Scope{}
	for _, scope := range current {
		configured[scope.Connection] = scope
	}

	var models []model
	for _, name := range token.Models {
		approval, approved := approvals[name]
		conf, exists := configured[name]
		if ModelLapsed(approval, approved, exists, conf.Disabled || conf.PastLimit(now), ids, now) {
			result.Lapsed = append(result.Lapsed, name)
			continue
		}
		models = append(models, model{name: name, approval: approval})
	}
	protected := map[string]bool{}
	for _, t := range tokens {
		for _, name := range t.Models {
			protected[name] = true
		}
	}

	var changes []openChange
	for name, scope := range configured {
		id, held := ids[scope.Credential]
		if !held || id == "" {
			continue
		}
		approval, approved := approvals[name]
		switch {
		case !approved:
			changes = append(changes, openChange{TokenChange{Connection: name, Kind: ChangeCreate}, scope, id,
				common(scope.Tools, listedOnly)})
		case !FingerprintMatches(approval.Fingerprint, scope, id):
			changes = append(changes, openChange{TokenChange{Connection: name, Kind: ChangeUpdate}, scope, id,
				common(scope.Tools, listedOnly)})
		}
	}
	for name, approval := range approvals {
		if _, exists := configured[name]; exists {
			continue
		}
		changes = append(changes, openChange{TokenChange{Connection: name, Kind: ChangeDelete}, approval.Scope,
			approval.CredentialID, nil})
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].change.Connection < changes[j].change.Connection })

	if len(only) > 0 {
		changes, result.NotOpen = limitTo(changes, only)
	}

	var covered []kitapproval.Item
	var deleted []string
	for _, c := range changes {
		change := c.change
		switch {
		case protected[change.Connection]:
			change.Gaps = []string{GapVorbild}
		default:
			change.Gaps = bestCover(models, c.scope, c.id, c.listedOnly)
		}
		// Switching a connection on again widens what its credential reaches, whatever a model allows.
		if old, ok := approvals[change.Connection]; ok && change.Kind == ChangeUpdate &&
			old.Scope.Disabled && !c.scope.Disabled {
			change.Gaps = append(change.Gaps, GapState)
		}
		// A limit that is set, lengthened or lifted widens what the credential reaches in time.
		if old, ok := approvals[change.Connection]; ok && change.Kind == ChangeUpdate &&
			c.scope.ActiveUntil != old.Scope.ActiveUntil && !shorterLimit(old.Scope.ActiveUntil, c.scope.ActiveUntil) {
			change.Gaps = append(change.Gaps, GapActiveUntil)
		}
		if old, ok := approvals[change.Connection]; !temporaryCovered(old, ok, c, now) {
			change.Gaps = append(change.Gaps, GapTemporaryTools)
		}
		if len(change.Gaps) == 0 {
			change.Approved = true
			if change.Kind == ChangeDelete {
				deleted = append(deleted, change.Connection)
			} else {
				covered = append(covered, itemOf(c.scope, c.id, connectionIDs[change.Connection]))
			}
		}
		result.Changes = append(result.Changes, change)
	}
	return result, covered, deleted
}

// openChange is one open change under decision: the scope it approves or whose approval it removes, the
// credential entry id that scope reads, and the tools among those of the scope that a connection offers only
// when its tools list names them. A delete releases no tool, so it has none of them.
type openChange struct {
	change     TokenChange
	scope      Scope
	id         string
	listedOnly []string
}

// limitTo keeps the changes of the connections only names, and returns, sorted, the names without a change.
func limitTo(changes []openChange, only []string) (kept []openChange, notOpen []string) {
	wanted := map[string]bool{}
	for _, name := range only {
		wanted[name] = true
	}
	for _, c := range changes {
		if wanted[c.change.Connection] {
			kept = append(kept, c)
			delete(wanted, c.change.Connection)
		}
	}
	for name := range wanted {
		notOpen = append(notOpen, name)
	}
	sort.Strings(notOpen)
	return kept, notOpen
}

// common returns the values that of holds too.
func common(values, of []string) []string {
	var both []string
	for _, value := range values {
		if slices.Contains(of, value) {
			both = append(both, value)
		}
	}
	return both
}

// bestCover returns nil when one of models covers scope, read with the credential entry id, and otherwise
// the gaps of the model that comes closest, fewest gaps first and then by name, or GapNoVorbild when there
// is no model at all.
func bestCover(models []model, scope Scope, id string, listedOnly []string) []string {
	if len(models) == 0 {
		return []string{GapNoVorbild}
	}
	var best []string
	for i, m := range models {
		gaps := coverGaps(m.approval, scope, id, listedOnly)
		if len(gaps) == 0 {
			return nil
		}
		if i == 0 || len(gaps) < len(best) {
			best = gaps
		}
	}
	return best
}

// coverGaps lists the fields of scope, read with the credential entry id, that the approved model does not
// cover, in a fixed order. listedOnly are the tools of scope that need a tools list naming them.
func coverGaps(vorbild Approval, scope Scope, id string, listedOnly []string) []string {
	ceiling, change := vorbild.Scope.Normalized(), scope.Normalized()
	var gaps []string
	if !sameService(change, ceiling) {
		gaps = append(gaps, GapService)
	}
	if change.Credential != ceiling.Credential || id != vorbild.CredentialID {
		gaps = append(gaps, GapCredential)
	}
	if change.ServiceAccount != ceiling.ServiceAccount {
		gaps = append(gaps, GapServiceAccount)
	}
	if !subset(change.Effects, ceiling.Effects) {
		gaps = append(gaps, GapEffects)
	}
	if !toolsWithin(change.Tools, ceiling.Tools, listedOnly) {
		gaps = append(gaps, GapTools)
	}
	// Targets compare by their exact entries: a provider's wildcard or pattern in the model covers only
	// that same entry, since the vault knows no provider's rules.
	if len(ceiling.Targets) > 0 && (len(change.Targets) == 0 || !subset(change.Targets, ceiling.Targets)) {
		gaps = append(gaps, GapTargets)
	}
	// Exclusions run the other way: the model's exclusions narrow it, so a change that drops one reaches
	// more than was approved. Kept or added exclusions stay covered.
	if !subset(ceiling.Exclude, change.Exclude) {
		gaps = append(gaps, GapExclude)
	}
	if len(ceiling.Paths) > 0 && !pathsWithin(change.Paths, ceiling.Paths) {
		gaps = append(gaps, GapPaths)
	}
	if !filesWithin(change.FilesRead, ceiling.FilesRead) || !filesWithin(change.FilesWrite, ceiling.FilesWrite) {
		gaps = append(gaps, GapFiles)
	}
	// Forward credentials compare by name and exact field list: a model covers a change only when every
	// credential the change releases is released by the model with the same fields, so a change that
	// releases more, or other fields, stays open.
	if !forwardWithin(change.Forward, ceiling.Forward) {
		gaps = append(gaps, GapForward)
	}
	return gaps
}

// toolsWithin reports whether a model with the tools list of covers a change with the list tools. A model
// without a list admits every tool of its effects but those of listedOnly, which effects alone never offer; one
// with a list admits only a change whose own list stays inside it, never one without a list.
func toolsWithin(tools, of, listedOnly []string) bool {
	if of == nil {
		return len(listedOnly) == 0
	}
	return tools != nil && subset(tools, of)
}

// forwardWithin reports whether every forward credential of forward is released, with the same fields, by
// one entry of of. Both are normalized. No entries are always covered, since they release nothing.
func forwardWithin(forward, of []ForwardSecret) bool {
	for _, entry := range forward {
		covered := false
		for _, base := range of {
			if base.Name == entry.Name && slices.Equal(base.Fields, entry.Fields) {
				covered = true
				break
			}
		}
		if !covered {
			return false
		}
	}
	return true
}

func subset(values, of []string) bool {
	for _, value := range values {
		if !slices.Contains(of, value) {
			return false
		}
	}
	return true
}

// sameService reports whether a and b name the same provider, addresses and CA certificates: a model covers
// no other service and no other trust in its addresses.
func sameService(a, b Scope) bool {
	return a.Provider == b.Provider && a.SameAddresses(b) && slices.Equal(a.CACertificates, b.CACertificates)
}

// filesWithin reports whether every entry of files lies inside one of bases, the entries of the same
// direction in the model. No entries are always covered, since they release nothing; any entry is
// uncovered where the model releases nothing in that direction.
func filesWithin(files, bases []string) bool {
	return len(files) == 0 || pathsWithin(files, bases)
}

// pathsWithin reports whether paths is not empty and every entry lies inside one of bases. An empty paths
// list means every project, which no bound model covers.
func pathsWithin(paths, bases []string) bool {
	if len(paths) == 0 {
		return false
	}
	for _, path := range paths {
		inside := false
		for _, base := range bases {
			if pathWithin(path, base) {
				inside = true
				break
			}
		}
		if !inside {
			return false
		}
	}
	return true
}

// pathWithin reports whether the paths entry path lies inside the entry base, both as written, "~" expanded,
// and with every symbolic link resolved, the way a binding is compared with a project: a link below base
// that leads elsewhere does not stay inside it.
func pathWithin(path, base string) bool {
	p, err := projectpath.Expand(path)
	if err != nil {
		return false
	}
	b, err := projectpath.Expand(base)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(p) || !filepath.IsAbs(b) {
		return false
	}
	p, b = filepath.Clean(p), filepath.Clean(b)
	return projectpath.Within(p, b) && projectpath.Within(projectpath.Canonical(p), projectpath.Canonical(b))
}

// PastLimit reports whether the scope's active_until limit lies at or before now. A limit that does not read
// counts as past.
func (s Scope) PastLimit(now time.Time) bool {
	if s.ActiveUntil == "" {
		return false
	}
	at, err := time.Parse(time.RFC3339, s.ActiveUntil)
	return err != nil || !now.Before(at)
}

// shorterLimit reports whether next is a limit that reads and ends before the limit prev that reads.
func shorterLimit(prev, next string) bool {
	before, err := time.Parse(time.RFC3339, prev)
	if err != nil {
		return false
	}
	after, err := time.Parse(time.RFC3339, next)
	return err == nil && after.Before(before)
}

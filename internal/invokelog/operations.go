package invokelog

import (
	"regexp"
	"strings"
)

// OperationConnectionTest logs a person's connection test, on the surface ("tui" or "web") that ran it, which
// reads the provider with the connection's secret. Its Effect is read and its Result success or the code of
// the failure; it holds no answer, address, or secret.
const OperationConnectionTest = "config.connection.test"

// isSurfaceRead reports whether operation is a read of a provider a person makes on the tui or web surface.
func isSurfaceRead(operation string) bool {
	return operation == OperationConnectionTest || IsTargetOperation(operation)
}

// The operations that log a change qconnect made to a connection in the configuration file, one entry per
// changed connection, with the connection's name and no value of it. Their Path is the surface that made the
// change, "tui", "web" or "cli", and their Effect is create, update, or delete respectively; a rename is an
// update that names the new name as Connection and the old one as FormerConnection.
const (
	OperationConnectionCreate = "config.connection.create"
	OperationConnectionChange = "config.connection.change"
	OperationConnectionDelete = "config.connection.delete"
	OperationConnectionRename = "config.connection.rename"
)

// The operations that log a consent a person gave or revoked for the credential of a connection, one entry
// per connection that uses the credential, with no value of it. Their Path is "cli" or "web", and a revocation
// also "tui". A grant is an update, a revocation a delete; the result of a revocation the provider did not
// confirm is RevokeUnconfirmed.
const (
	OperationConsentGrant  = "config.consent.grant"
	OperationConsentRevoke = "config.consent.revoke"
	RevokeUnconfirmed      = "unconfirmed"
)

// The operations that log a person's reading of a connection's provider to choose targets, on the surface
// ("tui" or "web") that did it; neither the CLI nor MCP chooses targets. Their Effect is read. A listing names the kind of the listed entries
// after a colon (TargetListOperation); neither entry holds a target, a name, or a search text.
const (
	OperationTargetList    = "config.target.list"
	OperationTargetResolve = "config.target.resolve"
)

// The operations of a target choice for a connection that is not saved yet, read before any approval of it
// with the surface's admin session. Their Connection is DraftConnection and they carry no connection id; a
// listing names its kind the way TargetListOperation does.
const (
	OperationDraftTargetList    = "config.target.draft.list"
	OperationDraftTargetResolve = "config.target.draft.resolve"
)

// DraftConnection is what the entry of a draft's target choice names as its connection. It is no valid
// connection name, so it never stands for a saved connection, and it carries nothing the person typed.
const DraftConnection = "(draft)"

// TargetListOperation is the operation of a listing of the entries of kind.
func TargetListOperation(kind string) string { return OperationTargetList + ":" + kind }

// DraftTargetListOperation is the operation of a listing of the entries of kind for a draft.
func DraftTargetListOperation(kind string) string { return OperationDraftTargetList + ":" + kind }

// IsTargetOperation reports whether operation is the one of a target listing or URL resolution, a draft's
// included.
func IsTargetOperation(operation string) bool {
	return operation == OperationTargetResolve || operation == OperationTargetList ||
		strings.HasPrefix(operation, OperationTargetList+":") || IsDraftTargetOperation(operation)
}

// IsDraftTargetOperation reports whether operation is the one of a draft's target listing or URL resolution.
func IsDraftTargetOperation(operation string) bool {
	return operation == OperationDraftTargetResolve || operation == OperationDraftTargetList ||
		strings.HasPrefix(operation, OperationDraftTargetList+":")
}

// The operations the vault process logs for its own decisions, which are not invokes: an approval with an
// agent token, a lock it decides on itself, and the outcome of a handover.
const (
	OperationApprove  = "vault.approve"
	OperationLock     = "vault.lock"
	OperationHandover = "vault.handover"
)

// OperationStoreRefreshToken logs one write of a rotated refresh token, the only role a run writes itself: by
// the vault process for an encrypted vault, by the run otherwise. Its Effect is update, its Connection the
// connection the write was made for, and its Result success, conflict where another writer stored first, or
// the code of the refusal or failure. It never holds a value or a hash of one.
const OperationStoreRefreshToken = "credential.store-refresh-token"

// The operations that log the events of a tool request, one entry per tool, with the connection and the
// requested tool (Fields.Tool) and nothing the requester wrote. A request is created over "cli" or "mcp", a
// decision is made over "tui" or "cli", and an expiry or a drop, which the process that notices it logs, may
// come from any path. Creating is a create, deciding an update, and expiring or dropping a delete. None of
// them is an invoke.
const (
	OperationRequestCreate  = "config.request.create"
	OperationRequestAccept  = "config.request.accept"
	OperationRequestDecline = "config.request.decline"
	OperationRequestBlock   = "config.request.block"
	OperationRequestExpire  = "config.request.expire"
	OperationRequestDrop    = "config.request.drop"
)

// The same events for a request to remove tools from a connection. Each entry still holds one tool, so the
// kind of the request is part of the operation name and never of a field the requester could fill.
const (
	OperationRequestRemoveCreate = "config.request.remove.create"
	OperationRequestRemoveExpire = "config.request.remove.expire"
	OperationRequestRemoveDrop   = "config.request.remove.drop"
	// A person's decision on such a request. Blocking does not exist for it.
	OperationRequestRemoveAccept  = "config.request.remove.accept"
	OperationRequestRemoveDecline = "config.request.remove.decline"
)

// The same events for a request to create a connection. The entry carries the requested name as the
// connection and one requested tool, and never the reason. Only a person in the TUI accepts such a request,
// because the connection is set up there with its credential.
const (
	OperationRequestConnectionCreate = "config.request.connection.create"
	OperationRequestConnectionExpire = "config.request.connection.expire"
	OperationRequestConnectionDrop   = "config.request.connection.drop"

	OperationRequestConnectionAccept  = "config.request.connection.accept"
	OperationRequestConnectionDecline = "config.request.connection.decline"
)

// requestOperations maps each tool request operation to its effect and the paths it may carry.
var requestOperations = map[string]struct {
	effect string
	paths  []string
}{
	OperationRequestCreate:  {"create", []string{"cli", "mcp"}},
	OperationRequestAccept:  {"update", []string{"tui", "cli"}},
	OperationRequestDecline: {"update", []string{"tui", "cli"}},
	OperationRequestBlock:   {"update", []string{"tui", "cli"}},
	OperationRequestExpire:  {"delete", []string{"cli", "mcp", "tui", "web"}},
	OperationRequestDrop:    {"delete", []string{"cli", "mcp", "tui", "web"}},

	OperationRequestRemoveCreate: {"create", []string{"cli", "mcp"}},
	OperationRequestRemoveExpire: {"delete", []string{"cli", "mcp", "tui", "web"}},
	OperationRequestRemoveDrop:   {"delete", []string{"cli", "mcp", "tui", "web"}},

	OperationRequestRemoveAccept:  {"update", []string{"tui", "cli"}},
	OperationRequestRemoveDecline: {"update", []string{"tui", "cli"}},

	OperationRequestConnectionCreate: {"create", []string{"cli", "mcp"}},
	OperationRequestConnectionExpire: {"delete", []string{"cli", "mcp", "tui", "web"}},
	OperationRequestConnectionDrop:   {"delete", []string{"cli", "mcp", "tui", "web"}},

	OperationRequestConnectionAccept:  {"update", []string{"tui"}},
	OperationRequestConnectionDecline: {"update", []string{"tui", "cli"}},
}

// IsRequestOperation reports whether operation is one of a tool request's events.
func IsRequestOperation(operation string) bool {
	_, ok := requestOperations[operation]
	return ok
}

// toolSegmentPattern is one dot-separated segment of a tool ID or prefix.
var toolSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// validToolRef reports whether tool has the form of a tool ID (at least three segments) or of a prefix,
// "<provider>.<segment>.*" with one trailing wildcard. It checks the form only, not whether a tool exists.
func validToolRef(tool string) bool {
	segments := strings.Split(tool, ".")
	if len(segments) < 3 || len(tool) > MaxTextLength {
		return false
	}
	if segments[len(segments)-1] == "*" {
		segments = segments[:len(segments)-1]
		if len(segments) < 2 {
			return false
		}
	}
	for _, segment := range segments {
		if !toolSegmentPattern.MatchString(segment) {
			return false
		}
	}
	return true
}

// OperationConfigMigrate logs that qconnect moved the configuration file to the schema named by Version. Its
// Path is "cli", whichever command migrated.
const OperationConfigMigrate = "config.migrate"

// The operations an MCP session logs besides the invokes it forwards, one entry per JSON-RPC exchange. The
// baseline pair is what every session loads before its first call; search and describe are the navigation
// that finds a tool. None of them names a connection, an effect, or anything the agent asked for. The
// baseline names contain a slash, which a tool ID segment never does, and the navigation names have two
// segments where a tool ID has at least three, so none can be the ID of a tool.
const (
	OperationMCPInitialize = "mcp/initialize"
	OperationMCPToolsList  = "mcp/tools-list"
	OperationMCPSearch     = "qconnect.search"
	OperationMCPDescribe   = "qconnect.describe"
)

// The navigation names of earlier releases. The log keeps entries under them, and without these names they
// would count as invokes of a tool. New entries never carry them.
const (
	legacyOperationMCPSearch   = "qatlas.search"
	legacyOperationMCPDescribe = "qatlas.describe"
)

// mcpOperations maps each reserved mcp operation to its area.
var mcpOperations = map[string]Area{
	OperationMCPInitialize: AreaBaseline, OperationMCPToolsList: AreaBaseline,
	OperationMCPSearch: AreaNavigation, OperationMCPDescribe: AreaNavigation,
	legacyOperationMCPSearch: AreaNavigation, legacyOperationMCPDescribe: AreaNavigation,
}

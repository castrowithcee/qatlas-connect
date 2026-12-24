package vault

import "time"

// ModelLapsed reports whether a model connection of an agent token covers nothing at now. approval is its
// approval and approved whether it has one; configured says that it is still a connection reading a vault
// credential, off that it is disabled or past its limit as configured; ids holds the credential entry ids by
// name.
func ModelLapsed(approval Approval, approved, configured, off bool, ids map[string]string, now time.Time) bool {
	if !approved || !configured || off {
		return true
	}
	id, held := ids[approval.Scope.Credential]
	return !held || id != approval.CredentialID || approval.Scope.Disabled || approval.Scope.PastLimit(now)
}

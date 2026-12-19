package tui

import "strings"

// tApprovalSecretOpen is the note of connections that stay open after a first secret was stored.
const tApprovalSecretOpen textID = "ApprovalSecretOpen"

func init() {
	pair := strings.SplitN("; %d connection(s) that already used this credential before stay open, review them in %s|; %d Connection(s), die dieses Credential schon vorher nutzten, bleiben offen, prüfe sie unter %s", "|", 2)
	textEN[tApprovalSecretOpen], textDE[tApprovalSecretOpen] = pair[0], pair[1]
}

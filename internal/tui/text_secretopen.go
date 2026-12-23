package tui

import "strings"

const (
	// tApprovalSecretOpen is the note of connections that stay open since their credential reads the vault only now.
	tApprovalSecretOpen textID = "ApprovalSecretOpen"
	// tApprovalFirstVaultRead is that note for the connection the form saved.
	tApprovalFirstVaultRead textID = "ApprovalFirstVaultRead"
)

func init() {
	for id, text := range map[textID]string{
		tApprovalSecretOpen:     "; %d connection(s) that already used this credential before stay open, review them in %s|; %d Connection(s), die dieses Credential schon vorher nutzten, bleiben offen, prüfe sie unter %s",
		tApprovalFirstVaultRead: "; %s stays open because it now reads from the vault for the first time: review everything it may do in %s|; %s bleibt offen, weil sie jetzt zum ersten Mal aus dem Tresor liest: unter %s alles prüfen, was sie darf",
	} {
		pair := strings.SplitN(text, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

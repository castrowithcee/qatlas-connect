package tui

const (
	tDefaultStoreRow        textID = "DefaultStoreRow"
	tDefaultStoreChecking   textID = "DefaultStoreChecking"
	tDefaultStoreKeyringOff textID = "DefaultStoreKeyringOff"
)

func init() {
	for id, texts := range map[textID][2]string{
		tDefaultStoreRow: {"Default store for secrets:", "Standard-Ablage für Secrets:"},
		tDefaultStoreChecking: {"the system keyring is still being checked; try again in a moment",
			"der System-Schlüsselbund wird noch geprüft; versuche es gleich noch einmal"},
		tDefaultStoreKeyringOff: {"the system keyring cannot be used here, so it cannot be chosen",
			"der System-Schlüsselbund ist hier nicht nutzbar und kann nicht gewählt werden"},
	} {
		textEN[id], textDE[id] = texts[0], texts[1]
	}
}

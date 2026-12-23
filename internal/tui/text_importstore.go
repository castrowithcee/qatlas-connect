package tui

const (
	tImStoreRow          textID = "ImStoreRow"
	tImStoreNotAvailable textID = "ImStoreNotAvailable"
	tImStoreReplaced     textID = "ImStoreReplaced"
	tImStoreKeyringOff   textID = "ImStoreKeyringOff"
)

func init() {
	for id, texts := range map[textID][2]string{
		tImStoreRow:          {"Secrets go to:", "Secrets gehen in:"},
		tImStoreNotAvailable: {"(not available)", "(nicht verfügbar)"},
		tImStoreReplaced: {"The system keyring cannot be used here, so the vault is chosen.",
			"Der System-Schlüsselbund ist hier nicht nutzbar, deshalb ist der Tresor gewählt."},
		tImStoreKeyringOff: {"the system keyring cannot be used here; the secrets of this import go to the vault",
			"der System-Schlüsselbund ist hier nicht nutzbar; die Secrets dieses Imports gehen in den Tresor"},
	} {
		textEN[id], textDE[id] = texts[0], texts[1]
	}
}

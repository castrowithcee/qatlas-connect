package tui

const (
	tStorageKeyringOff textID = "StorageKeyringOff"
	tStorageSwapped    textID = "StorageSwapped"
)

func init() {
	for id, texts := range map[textID][2]string{
		tStorageKeyringOff: {"the system keyring cannot be used here",
			"der System-Schlüsselbund ist hier nicht nutzbar"},
		tStorageSwapped: {"keyring not usable here, vault chosen",
			"Schlüsselbund hier nicht nutzbar, Tresor gewählt"},
	} {
		textEN[id], textDE[id] = texts[0], texts[1]
	}
}

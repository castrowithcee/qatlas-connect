package tui

import "strings"

// vaultActionWindowKey is the action row of the Vault page that asks for the passphrase of this window while
// only a vault process holds the vault open.
const (
	vaultActionWindowKey = "window-key"
	windowKeyLabel       = "window passphrase"
)

// Texts of the Vault page while only a vault process holds the vault, kept apart from the large catalogs.
const (
	tVaultStateProcessOnly    textID = "VaultStateProcessOnly"
	tVaultSettingsProcessOnly textID = "VaultSettingsProcessOnly"
	tVaultWindowKeyHint       textID = "VaultWindowKeyHint"
	tVaultWindowKeyDetail     textID = "VaultWindowKeyDetail"
)

func init() {
	for id, texts := range map[textID]string{
		tVaultStateProcessOnly:    "encrypted, unlocked in the vault process, not in this window|verschlüsselt, im Tresorprozess entsperrt, nicht in diesem Fenster",
		tVaultSettingsProcessOnly: "needs the passphrase for this window (row above)|braucht die Passphrase für dieses Fenster (Zeile oben)",
		tVaultWindowKeyHint:       "{enter} enters the passphrase for this window|{enter} gibt die Passphrase für dieses Fenster ein",
		tVaultWindowKeyDetail: "the vault is unlocked in the vault process, but not in this window, so its settings cannot be shown. {enter} enters the passphrase for this window; the vault process stays unlocked|" +
			"Der Tresor ist im Tresorprozess entsperrt, aber nicht in diesem Fenster, daher lassen sich seine Einstellungen nicht anzeigen. {enter} gibt die Passphrase für dieses Fenster ein, der Tresorprozess bleibt entsperrt",
		labelID(windowKeyLabel): "window passphrase|Passphrase für dieses Fenster",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

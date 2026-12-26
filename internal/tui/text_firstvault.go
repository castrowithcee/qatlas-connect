package tui

import "strings"

// Texts of the first start without a vault.
const (
	tFirstVaultTitle      textID = "FirstVaultTitle"
	tFirstVaultIntro      textID = "FirstVaultIntro"
	tFirstVaultProtected  textID = "FirstVaultProtected"
	tFirstVaultRecovery   textID = "FirstVaultRecovery"
	tFirstVaultLost       textID = "FirstVaultLost"
	tFirstPassphraseTitle textID = "FirstPassphraseTitle"
	tFirstPassphraseHint  textID = "FirstPassphraseHint"
	tFirstVaultLater      textID = "FirstVaultLater"
	tStepFirstVault       textID = "StepFirstVault"
	tVaultDoneCreate      textID = "VaultDoneCreate"
)

func init() {
	for id, texts := range map[textID]string{
		tFirstVaultTitle:                "Welcome: set up the vault|Willkommen: Tresor einrichten",
		tFirstVaultIntro:                "The vault keeps your logins, such as passwords and keys, encrypted on this device.|Der Tresor verwahrt deine Zugangsdaten, etwa Passwörter und Schlüssel, verschlüsselt auf diesem Gerät.",
		tFirstVaultProtected:            "A passphrase that you choose now protects it.|Eine Passphrase, die du jetzt wählst, schützt ihn.",
		tFirstVaultRecovery:             "After that you get a recovery key, with which you can replace a forgotten passphrase.|Danach bekommst du einen Wiederherstellungsschlüssel, mit dem du eine vergessene Passphrase ersetzen kannst.",
		tFirstVaultLost:                 "If you lose both, you can no longer get at the contents. You then start with an empty vault and enter your logins again. What you no longer have, you must have issued anew by its service.|Verlierst du beides, kommst du nicht mehr an den Inhalt. Du beginnst dann mit einem leeren Tresor und trägst deine Zugangsdaten neu ein. Was du nicht mehr hast, musst du beim Dienst neu ausstellen.",
		tFirstPassphraseTitle:           "Choose your passphrase|Passphrase wählen",
		tFirstPassphraseHint:            "typed masked and twice|verdeckt und zweimal eingegeben",
		tFirstVaultLater:                "no vault set up; the Overview offers it again|Kein Tresor eingerichtet. Die Übersicht bietet es wieder an",
		tStepFirstVault:                 "set up the vault: choose a passphrase|Tresor einrichten: Passphrase wählen",
		hintLabelID("{enter} continue"): "continue|weiter",
		hintLabelID("{back} later"):     "later|später",
		tVaultDoneCreate:                "the vault is set up|Der Tresor ist eingerichtet",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

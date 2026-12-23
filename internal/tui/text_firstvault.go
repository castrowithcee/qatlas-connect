package tui

import "strings"

// Texts of the first start without a vault.
const (
	tFirstVaultTitle      textID = "FirstVaultTitle"
	tFirstVaultIntro      textID = "FirstVaultIntro"
	tFirstVaultForgotten  textID = "FirstVaultForgotten"
	tFirstPassphraseTitle textID = "FirstPassphraseTitle"
	tFirstPassphraseHint  textID = "FirstPassphraseHint"
	tFirstVaultLater      textID = "FirstVaultLater"
	tStepFirstVault       textID = "StepFirstVault"
	tVaultDoneCreate      textID = "VaultDoneCreate"
)

func init() {
	for id, texts := range map[textID]string{
		tFirstVaultTitle:                "Welcome: set up the vault|Willkommen: Tresor einrichten",
		tFirstVaultIntro:                "The vault keeps your logins, such as passwords and keys, encrypted on this device. A passphrase that you choose now protects it. That is a long password.|Der Tresor verwahrt deine Zugangsdaten, etwa Passwörter und Schlüssel, verschlüsselt auf diesem Gerät. Eine Passphrase, die du jetzt wählst, schützt ihn. Das ist ein langes Passwort.",
		tFirstVaultForgotten:            "A forgotten passphrase cannot be recovered. You then have to get every password and key anew from its service.|Eine vergessene Passphrase lässt sich nicht wiederherstellen. Dann musst du jedes Passwort und jeden Schlüssel beim Dienst neu ausstellen lassen.",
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

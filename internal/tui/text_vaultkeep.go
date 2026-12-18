package tui

import "strings"

// Texts of keeping the vault unlocked, kept apart from the large catalogs.
const (
	tVaultUnlockedKept       textID = "VaultUnlockedKept"
	tVaultKeepHint           textID = "VaultKeepHint"
	tVaultKeepDetail         textID = "VaultKeepDetail"
	tAskKeepUnlocked         textID = "AskKeepUnlocked"
	tKeepUnlockedTitle       textID = "KeepUnlockedTitle"
	tKeepUnlockedConsequence textID = "KeepUnlockedConsequence"
	tKeepUnlockedDetail      textID = "KeepUnlockedDetail"
)

func init() {
	for id, texts := range map[textID]string{
		tVaultUnlockedKept: "vault stays unlocked|Tresor bleibt entsperrt",
		tVaultKeepHint:     "on: the vault opens by itself after a restart; idle time and max unlock do not apply|an: Der Tresor öffnet sich nach einem Neustart selbst, Leerlauf und Höchstdauer gelten nicht",
		tVaultKeepDetail: "on: the first call after a restart opens the vault with a machine key stored on this device, so it stays unlocked until it is locked; the idle time and the maximum unlock time do not apply. Managing actions still ask for the passphrase, and locking the vault removes the machine key: it then stays locked until the passphrase is given, also after a restart. Turning it on asks for a confirmation. Stored in the encrypted vault, saved with {save}|" +
			"an: Der erste Aufruf nach einem Neustart öffnet den Tresor mit einem Maschinenschlüssel, der auf diesem Gerät liegt. Der Tresor bleibt entsperrt, bis er gesperrt wird, und Leerlauf und Höchstdauer gelten nicht. Verwalten verlangt weiter die Passphrase, und Sperren entfernt den Maschinenschlüssel: Der Tresor bleibt dann bis zur Passphrase zu, auch nach einem Neustart. Das Einschalten fragt vorher nach. Im verschlüsselten Tresor gespeichert, {save} speichert",
		tAskKeepUnlocked:                            "Keep the vault unlocked|Tresor entsperrt lassen",
		tKeepUnlockedTitle:                          "Keep the vault unlocked?|Tresor entsperrt lassen?",
		tKeepUnlockedConsequence:                    "warning: every program of this user can open the vault with the machine key stored on this device, and so can anyone who copies the whole disk or takes a device without disk encryption|Warnung: Jedes Programm dieses Benutzers kann den Tresor mit dem Maschinenschlüssel öffnen, der auf diesem Gerät liegt. Wer die ganze Platte kopiert oder ein Gerät ohne Plattenverschlüsselung stiehlt, ebenso",
		tKeepUnlockedDetail:                         "the vault opens after a restart without the passphrase; managing actions and locking keep working as before|Der Tresor öffnet sich nach einem Neustart ohne Passphrase. Verwalten und Sperren funktionieren wie bisher",
		labelID(keepUnlockedLabel):                  "keep unlocked|entsperrt lassen",
		valueID(keepUnlockedLabel, keepUnlockedOn):  "on|an",
		valueID(keepUnlockedLabel, keepUnlockedOff): "off|aus",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

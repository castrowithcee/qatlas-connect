package tui

import "strings"

// Texts of the view of a new recovery key.
const (
	tRecoveryTitle      textID = "RecoveryTitle"
	tRecoveryWrite      textID = "RecoveryWrite"
	tRecoveryNote       textID = "RecoveryNote"
	tRecoveryFailed     textID = "RecoveryFailed"
	tRecoveryFailedNote textID = "RecoveryFailedNote"
	tBusyRecoveryKey    textID = "BusyRecoveryKey"
	tQuitWaitRecovery   textID = "QuitWaitRecovery"
)

func init() {
	for id, texts := range map[textID]string{
		tRecoveryTitle: "Recovery key|Wiederherstellungsschlüssel",
		tRecoveryWrite: "Write this key down now|Schreib diesen Schlüssel jetzt auf",
		tRecoveryNote: "You see it only this once. If you forget your passphrase, you set a new one with it. Keep it outside this device, for example on paper or in a password manager on another device. Whoever has it and the files of the vault can read everything in it." +
			"|Du siehst ihn nur dieses eine Mal. Vergisst du deine Passphrase, legst du damit eine neue fest. Bewahre ihn außerhalb dieses Geräts auf, etwa auf Papier oder in einem Passwortmanager auf einem anderen Gerät. Wer ihn und die Dateien des Tresors hat, kann alles darin lesen.",
		tRecoveryFailed: "There is no recovery key yet|Es gibt noch keinen Wiederherstellungsschlüssel",
		tRecoveryFailedNote: "Making it failed. The vault and everything in it are fine. Make the key later in a terminal with: qconnect vault recovery-key create" +
			"|Das Anlegen ist fehlgeschlagen. Der Tresor und alles darin sind in Ordnung. Lege den Schlüssel später in einem Terminal an mit: qconnect vault recovery-key create",
		tBusyRecoveryKey:                  "making the recovery key|Wiederherstellungsschlüssel wird angelegt",
		tQuitWaitRecovery:                 "Write the recovery key down first|Schreib zuerst den Wiederherstellungsschlüssel auf",
		hintLabelID("{yes} written down"): "I have written it down|habe ich aufgeschrieben",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

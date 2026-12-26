package tui

import "strings"

// Texts of the way out of a forgotten passphrase.
const (
	tResetTitle    textID = "ResetTitle"
	tResetHint     textID = "ResetHint"
	tResetEmpty    textID = "ResetEmpty"
	tResetWrong    textID = "ResetWrong"
	tResetGone     textID = "ResetGone"
	tResetDone     textID = "ResetDone"
	tResetDoneNote textID = "ResetDoneNote"
	tResetKept     textID = "ResetKept"
	tResetFailed   textID = "ResetFailed"

	tResetMachineKey textID = "ResetMachineKey"
)

func init() {
	for id, texts := range map[textID]string{
		hintLabelID("{next} forgotten"):         "forgot it?|vergessen?",
		hintLabelID("{back} to the passphrase"): "back|zurück",
		tResetTitle:                             "Forgotten passphrase|Passphrase vergessen",
		tResetHint: "Enter your recovery key, then a new passphrase." +
			"|Gib deinen Wiederherstellungsschlüssel ein, danach eine neue Passphrase.",
		tResetEmpty: "nothing was typed; enter the recovery key|Nichts eingegeben. Gib den Wiederherstellungsschlüssel ein",
		tResetWrong: "wrong recovery key, only the latest one works; nothing changed" +
			"|Falscher Schlüssel, nur der neueste gilt. Nichts geändert",
		tResetGone: "nothing changed; the vault has no recovery key any more" +
			"|Nichts geändert. Der Tresor hat keinen Wiederherstellungsschlüssel mehr",
		tResetKept:   "The passphrase stays as it is|Die Passphrase bleibt, wie sie ist",
		tResetFailed: "That did not work|Das hat nicht geklappt",
		tResetMachineKey: "Only the key that opens the vault without you could not be renewed. Unlock the vault once with the new passphrase to make up for it." +
			"|Nur der Schlüssel, der den Tresor ohne dich öffnet, ließ sich nicht erneuern. Entsperre den Tresor einmal mit der neuen Passphrase, um das nachzuholen.",
		tResetDone: "The new passphrase is set|Die neue Passphrase ist festgelegt",
		tResetDoneNote: "Everything in the vault is still there, and the recovery key stays valid. Enter the new passphrase when you are asked for it." +
			"|Alles im Tresor ist noch da, und der Wiederherstellungsschlüssel gilt weiter. Gib die neue Passphrase ein, wenn du danach gefragt wirst.",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

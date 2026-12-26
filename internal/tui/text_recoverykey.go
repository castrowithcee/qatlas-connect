package tui

import "strings"

// Texts of the recovery key: the view of a new one and its rows on the Vault page.
const (
	tRecoveryTitle           textID = "RecoveryTitle"
	tRecoveryWrite           textID = "RecoveryWrite"
	tRecoveryNote            textID = "RecoveryNote"
	tRecoveryFailed          textID = "RecoveryFailed"
	tRecoveryFailedNote      textID = "RecoveryFailedNote"
	tRecoveryNotReplaced     textID = "RecoveryNotReplaced"
	tRecoveryNotReplacedNote textID = "RecoveryNotReplacedNote"
	tBusyRecoveryKey         textID = "BusyRecoveryKey"
	tQuitWaitRecovery        textID = "QuitWaitRecovery"

	tRecoveryStateNone        textID = "RecoveryStateNone"
	tRecoveryStatePresent     textID = "RecoveryStatePresent"
	tRecoveryMakeHint         textID = "RecoveryMakeHint"
	tRecoveryMakeDetail       textID = "RecoveryMakeDetail"
	tRecoveryReplaceHint      textID = "RecoveryReplaceHint"
	tRecoveryReplaceDetail    textID = "RecoveryReplaceDetail"
	tRecoveryRemoveHint       textID = "RecoveryRemoveHint"
	tRecoveryRemoveDetail     textID = "RecoveryRemoveDetail"
	tRecoveryMakeTitle        textID = "RecoveryMakeTitle"
	tRecoveryMakeAsk          textID = "RecoveryMakeAsk"
	tRecoveryReplaceTitle     textID = "RecoveryReplaceTitle"
	tRecoveryReplaceAsk       textID = "RecoveryReplaceAsk"
	tRecoveryRemoveTitle      textID = "RecoveryRemoveTitle"
	tRecoveryRemoveAsk        textID = "RecoveryRemoveAsk"
	tRecoveryRemoved          textID = "RecoveryRemoved"
	tRecoveryChangedElsewhere textID = "RecoveryChangedElsewhere"
	tBusyRemovingRecovery     textID = "BusyRemovingRecovery"
)

func init() {
	for id, texts := range map[textID]string{
		tRecoveryTitle: "Recovery key|Wiederherstellungsschlüssel",
		tRecoveryWrite: "Write this key down now|Schreib diesen Schlüssel jetzt auf",
		tRecoveryNote: "You see it only this once. If you forget your passphrase, you set a new one with it. Keep it outside this device, for example on paper or in a password manager on another device. Whoever has it and the files of the vault can read everything in it." +
			"|Du siehst ihn nur dieses eine Mal. Vergisst du deine Passphrase, legst du damit eine neue fest. Bewahre ihn außerhalb dieses Geräts auf, etwa auf Papier oder in einem Passwortmanager auf einem anderen Gerät. Wer ihn und die Dateien des Tresors hat, kann alles darin lesen.",
		tRecoveryFailed: "There is no recovery key yet|Es gibt noch keinen Wiederherstellungsschlüssel",
		tRecoveryFailedNote: "Making it failed. The vault and everything in it are fine. Make the key later under Settings, Vault, or in a terminal with: qconnect vault recovery-key create" +
			"|Das Anlegen ist fehlgeschlagen. Der Tresor und alles darin sind in Ordnung. Lege den Schlüssel später unter Einstellungen, Tresor an oder in einem Terminal mit: qconnect vault recovery-key create",
		tRecoveryNotReplaced: "There is no new recovery key|Es gibt keinen neuen Wiederherstellungsschlüssel",
		tRecoveryNotReplacedNote: "Making it failed. The vault and everything in it are fine. Replace the key again before you rely on the one you have so far." +
			"|Das Anlegen ist fehlgeschlagen. Der Tresor und alles darin sind in Ordnung. Ersetze den Schlüssel noch einmal, bevor du dich auf den bisherigen verlässt.",
		tBusyRecoveryKey:                  "making the recovery key|Wiederherstellungsschlüssel wird angelegt",
		tQuitWaitRecovery:                 "Write the recovery key down first|Schreib zuerst den Wiederherstellungsschlüssel auf",
		hintLabelID("{yes} written down"): "I have written it down|habe ich aufgeschrieben",

		labelID(recoveryKeyLabel):        "recovery key|Wiederherstellungsschlüssel",
		labelID(makeRecoveryKeyLabel):    "create recovery key|Schlüssel anlegen",
		labelID(replaceRecoveryKeyLabel): "replace recovery key|Schlüssel ersetzen",
		labelID(removeRecoveryKeyLabel):  "remove recovery key|Schlüssel entfernen",
		tRecoveryStateNone:               "none|keiner",
		tRecoveryStatePresent:            "present|vorhanden",
		tRecoveryMakeHint:                "{enter} makes a key for a forgotten passphrase|{enter} legt einen Schlüssel für eine vergessene Passphrase an",
		tRecoveryMakeDetail: "{enter} asks for the current passphrase and makes a recovery key, which you see once. With it you set a new passphrase if you forget yours" +
			"|{enter} fragt nach der aktuellen Passphrase und legt einen Wiederherstellungsschlüssel an, den du einmal siehst. Mit ihm legst du eine neue Passphrase fest, wenn du deine vergisst",
		tRecoveryReplaceHint: "{enter} makes a new key, the earlier one ends|{enter} legt einen neuen an, der bisherige gilt nicht mehr",
		tRecoveryReplaceDetail: "{enter} asks for the current passphrase and makes a new recovery key, which you see once. The earlier one opens nothing any more" +
			"|{enter} fragt nach der aktuellen Passphrase und legt einen neuen Wiederherstellungsschlüssel an, den du einmal siehst. Der bisherige öffnet dann nichts mehr",
		tRecoveryRemoveHint: "{enter} removes the key|{enter} entfernt den Schlüssel",
		tRecoveryRemoveDetail: "{enter} asks for the current passphrase and removes the recovery key. After that nothing replaces a forgotten passphrase" +
			"|{enter} fragt nach der aktuellen Passphrase und entfernt den Wiederherstellungsschlüssel. Danach ersetzt nichts eine vergessene Passphrase",
		tRecoveryMakeTitle:    "Create a recovery key|Schlüssel anlegen",
		tRecoveryMakeAsk:      "Your current passphrase makes a recovery key, which you see once.|Deine aktuelle Passphrase legt einen Wiederherstellungsschlüssel an, den du einmal siehst.",
		tRecoveryReplaceTitle: "Replace the recovery key|Schlüssel ersetzen",
		tRecoveryReplaceAsk:   "Your earlier recovery key then opens nothing any more. To go on, enter your current passphrase.|Dein bisheriger Wiederherstellungsschlüssel öffnet dann nichts mehr. Gib zum Fortfahren deine aktuelle Passphrase ein.",
		tRecoveryRemoveTitle:  "Remove the recovery key|Schlüssel entfernen",
		tRecoveryRemoveAsk:    "If you then forget your passphrase, you lose everything in the vault. To go on, enter your current passphrase.|Vergisst du danach deine Passphrase, verlierst du alles im Tresor. Gib zum Fortfahren deine aktuelle Passphrase ein.",
		tRecoveryRemoved:      "The recovery key is removed|Der Wiederherstellungsschlüssel ist entfernt",
		tRecoveryChangedElsewhere: "Nothing changed. Meanwhile the recovery key was made or removed in another window or a terminal. The page now shows what applies" +
			"|Nichts geändert. Der Wiederherstellungsschlüssel wurde inzwischen in einem anderen Fenster oder Terminal angelegt oder entfernt. Die Seite zeigt jetzt den aktuellen Stand",
		tBusyRemovingRecovery: "removing the recovery key|Wiederherstellungsschlüssel wird entfernt",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

package tui

import "strings"

// Texts of starting over with an empty vault.
const (
	tStartOverTitle      textID = "StartOverTitle"
	tStartOverAsk        textID = "StartOverAsk"
	tStartOverFinish     textID = "StartOverFinish"
	tStartOverCutShort   textID = "StartOverCutShort"
	tStartOverLost       textID = "StartOverLost"
	tStartOverKept       textID = "StartOverKept"
	tStartOverTryKey     textID = "StartOverTryKey"
	tStartOverDropped    textID = "StartOverDropped"
	tStartOverUnsaved    textID = "StartOverUnsaved"
	tStartOverStillOpen  textID = "StartOverStillOpen"
	tStartOverDone       textID = "StartOverDone"
	tStartOverFolder     textID = "StartOverFolder"
	tStartOverMissing    textID = "StartOverMissing"
	tStartOverSecrets    textID = "StartOverSecrets"
	tStartOverCopies     textID = "StartOverCopies"
	tStartOverCopiesNote textID = "StartOverCopiesNote"
	tStartOverCopiesWhy  textID = "StartOverCopiesWhy"
	tStartOverThenStores textID = "StartOverThenStores"
	tStartOverChanged    textID = "StartOverChanged"
	tStartOverHint       textID = "StartOverHint"
	tStartOverDetail     textID = "StartOverDetail"
	tBusyStartOver       textID = "BusyStartOver"
	tQuitWaitStartOver   textID = "QuitWaitStartOver"
)

func init() {
	for id, texts := range map[textID]string{
		hintLabelID("{next} key lost"):       "key lost?|Schlüssel verloren?",
		hintLabelID("{next} have the key"):   "use the key|zum Schlüssel",
		hintLabelID("{yes} start over"):      "start over|neu beginnen",
		hintLabelID("{enter} delete copies"): "delete, continue|löschen und weiter",

		tStartOverTitle:  "Start over with an empty vault|Mit leerem Tresor neu beginnen",
		tStartOverAsk:    "Start over with an empty vault?|Mit einem leeren Tresor neu beginnen?",
		tStartOverFinish: "Finish starting over?|Neubeginn zu Ende führen?",
		tStartOverCutShort: "Starting over was cut off, so no passphrase opens the vault now. The old vault is not lost. Finish it, and you have an empty vault." +
			"|Der Neubeginn wurde unterbrochen, deshalb öffnet jetzt keine Passphrase den Tresor. Der alte Tresor ist nicht verloren. Führe den Neubeginn zu Ende, dann hast du einen leeren Tresor.",
		tStartOverLost: "You lose every password and key in the vault, the approvals of your connections, the agent tokens and the vault settings." +
			"|Du verlierst alle Passwörter und Schlüssel im Tresor, die Freigaben deiner Connections, die Agent-Tokens und die Tresor-Einstellungen.",
		tStartOverKept: "You keep your services and connections, and the old vault, still encrypted, in a folder of its own." +
			"|Du behältst deine Services und Connections und den alten Tresor, weiter verschlüsselt, in einem eigenen Ordner.",
		tStartOverTryKey: "Do you have the recovery key? Then use it instead. It sets a new passphrase, and you lose nothing." +
			"|Hast du den Wiederherstellungsschlüssel? Dann nimm ihn. Er legt eine neue Passphrase fest, und du verlierst nichts.",
		tStartOverDropped: "Your unsaved changes to the vault settings are dropped, since they belong to the old vault." +
			"|Deine ungespeicherten Änderungen an den Tresor-Einstellungen entfallen, denn sie gehören zum alten Tresor.",
		tStartOverUnsaved: "What you typed in this window is not saved yet. It stays open, and you save it again afterwards." +
			"|Deine Eingaben in diesem Fenster sind noch nicht gespeichert. Sie bleiben offen, und du speicherst sie danach noch einmal.",
		tStartOverStillOpen: "What you typed before is still open and not saved yet|Deine Eingaben von vorhin sind noch offen und nicht gespeichert",
		tStartOverDone:      "The vault is empty now and has the new passphrase|Der Tresor ist jetzt leer und hat die neue Passphrase",
		tStartOverFolder: "The old vault is kept, still encrypted. Its old passphrase opens it, should you find it again:" +
			"|Der alte Tresor bleibt verschlüsselt erhalten. Findest du seine alte Passphrase wieder, öffnet sie ihn:",
		tStartOverMissing: "Credentials that need their secret again:|Credentials, denen jetzt das Secret fehlt:",
		tStartOverSecrets: "Enter each secret again under Library, Credentials, or import an encrypted export under Settings, Transfer. A connection works again once it has its secret and you approved it under Access, Approvals." +
			"|Trag jedes Secret neu ein, unter Bibliothek, Credentials, oder importiere einen verschlüsselten Export unter Einstellungen, Übertragung. Eine Connection läuft erst wieder, wenn sie ihr Secret hat und du sie unter Zugriff, Freigaben freigegeben hast.",
		tStartOverCopies:     "Unencrypted copies are deleted next|Als Nächstes werden unverschlüsselte Kopien gelöscht",
		tStartOverCopiesNote: "First copy what you need out of these readable files:|Hol zuerst heraus, was du aus diesen lesbaren Dateien brauchst:",
		tStartOverCopiesWhy: "They are copies of an earlier vault and may hold lost secrets. Every entry of the new passphrase deletes them, also in another window or a terminal." +
			"|Es sind Kopien eines früheren Tresors, vielleicht mit verlorenen Secrets. Jede Eingabe der neuen Passphrase löscht sie, auch in einem anderen Fenster oder Terminal.",
		tStartOverThenStores: "After that, what you wanted to store goes into the new vault.|Danach kommt in den neuen Tresor, was du speichern wolltest.",
		tStartOverChanged: "Nothing changed. Meanwhile the vault was changed in another window or a terminal. Look at it before you start over" +
			"|Nichts geändert. Der Tresor wurde inzwischen in einem anderen Fenster oder Terminal geändert. Sieh ihn dir an, bevor du neu beginnst",
		tBusyStartOver:     "making the empty vault|Der leere Tresor wird angelegt",
		tQuitWaitStartOver: "Read first what changed|Lies zuerst, was sich geändert hat",

		labelID(startOverLabel): "start over|neu beginnen",
		tStartOverHint:          "{enter} begins with an empty vault|{enter} beginnt mit einem leeren Tresor",
		tStartOverDetail: "{enter} asks first, then sets the old vault aside and makes an empty one. For a passphrase and a recovery key that are both lost" +
			"|{enter} fragt erst nach, legt dann den alten Tresor beiseite und legt einen leeren an. Für den Fall, dass Passphrase und Wiederherstellungsschlüssel verloren sind",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

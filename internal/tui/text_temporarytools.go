package tui

import "strings"

// Texts of the tools offered for a limited time, kept apart from the large catalogs.
const (
	tLimitHint        textID = "LimitHint"
	tLimitDetail      textID = "LimitDetail"
	tLimitUntil       textID = "LimitUntil"
	tLimitPending     textID = "LimitPending"
	tLimitEnds        textID = "LimitEnds"
	tLimitSettles     textID = "LimitSettles"
	tLimitLasting     textID = "LimitLasting"
	tLimitBy          textID = "LimitBy"
	tLimitLastingNote textID = "LimitLastingNote"
	tLimitRefused     textID = "LimitRefused"
	tLimitChoiceEnd   textID = "LimitChoiceEnd"
	tLimitChoiceUndo  textID = "LimitChoiceUndo"
	tLimitCustomTitle textID = "LimitCustomTitle"
	tLimitLeftUntil   textID = "LimitLeftUntil"
	tLimitOneTool     textID = "LimitOneTool"
	tLimitTools       textID = "LimitTools"
	tLimitRange       textID = "LimitRange"
)

func init() {
	for id, texts := range map[textID]string{
		tLimitHint:              "{enter} offers single tools for a limited time|{enter} gibt einzelne Tools auf Zeit frei",
		tLimitDetail:            "{enter} opens the tools. For one this connection does not offer you choose how long it does, which counts from saving. After that it is refused again by itself, and every other tool stays as it is. You can set a new duration or end it early at any time.|{enter} öffnet die Tools. Für ein Tool, das diese Connection nicht anbietet, wählst du, wie lange sie es anbietet. Die Dauer zählt ab dem Speichern. Danach ist das Tool von selbst wieder gesperrt, alle anderen Tools bleiben unverändert. Du kannst jederzeit eine neue Dauer wählen oder die Freigabe vorzeitig beenden.",
		tLimitUntil:             "until %s|bis %s",
		tLimitPending:           "%s once saved|%s ab Speichern",
		tLimitEnds:              "ends on saving|endet beim Speichern",
		tLimitSettles:           "limit ends on saving, always offered|Befristung endet beim Speichern, dauerhaft angeboten",
		tLimitLasting:           "always offered|dauerhaft",
		tLimitBy:                "%s by %s|%s über %s",
		tLimitLastingNote:       "This tool is always offered. To limit it, first take it out of the selection.|Dieses Tool ist dauerhaft angeboten. Nimm es zuerst aus der Auswahl, um es zu befristen.",
		tLimitRefused:           "Not possible: %s|Nicht möglich: %s",
		tLimitChoiceEnd:         "end on saving|beim Speichern beenden",
		tLimitChoiceUndo:        "undo the change|Änderung zurücknehmen",
		tLimitCustomTitle:       "Custom duration|Eigene Dauer",
		tLimitLeftUntil:         "%s left, until %s|noch %s, bis %s",
		tLimitOneTool:           "1 tool %s|1 Tool %s",
		tLimitTools:             "%d tools %s|%d Tools %s",
		tLimitRange:             "%s to %s|%s bis %s",
		columnID("duration"):    "duration|Dauer",
		labelID(temporaryLabel): "temporary|Auf Zeit",
		wordID("Temporary"):     "Temporary|Auf Zeit",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

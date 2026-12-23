package tui

import "strings"

// Texts of a rename running in the background, kept apart from the large catalogs.
const (
	tBusyPlanningRename textID = "BusyPlanningRename"
	tBusyRenaming       textID = "BusyRenaming"
	tChangeWait         textID = "ChangeWait"
)

func init() {
	for id, texts := range map[textID]string{
		tBusyPlanningRename: "planning the rename|Umbenennung wird geplant",
		tBusyRenaming:       "renaming %s to %s|%s wird in %s umbenannt",
		tChangeWait:         "Wait until %s finishes.|Warten, bis %s fertig ist.",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

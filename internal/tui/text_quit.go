package tui

import "strings"

// Texts of what quitting waits for besides an export or an import.
const (
	tQuitWaitSave   textID = "QuitWaitSave"
	tQuitWaitUpdate textID = "QuitWaitUpdate"
	tQuitAnyway     textID = "QuitAnyway"
)

func init() {
	for id, texts := range map[textID]string{
		tQuitWaitSave:   "Wait until the changes are saved|Warten, bis die Änderungen gespeichert sind",
		tQuitWaitUpdate: "Wait until the update is installed|Warten, bis das Update installiert ist",
		tQuitAnyway:     ", ctrl+c again quits anyway|, ctrl+c erneut beendet trotzdem",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

package tui

import (
	"slices"

	"github.com/castrowithcee/qatlas-kit/helppages"
)

// helpMissing are the screens that have no help page yet, each with the reason. The list only shrinks: a
// page for an entry, or an entry for a screen that is gone, fails TestHelpPagesCoverTheScreens.
func helpMissing() []helppages.MissingPage {
	return missingOperation
}

// because excuses screens with one reason.
func because(reason string, screens ...string) []helppages.MissingPage {
	out := make([]helppages.MissingPage, len(screens))
	for i, screen := range screens {
		out[i] = helppages.MissingPage{Screen: screen, Reason: reason}
	}
	return out
}

// missingOperation: the log, the settings, export and import, update and self-test, and the overlays.
var missingOperation = slices.Concat(
	because("area and log of the activity", "activity", "activity/list", "activity/empty", "activity/detail",
		"logs/filter", "logs/date"),
	because("area of the settings", "settings", "settings/general"),
	because("page of export and import", "settings/transfer"),
	because("step of the export", "export/select", "export/mode", "export/passphrase", "export/plain", "export/target",
		"export/preview", "export/result", "dialog:ExportFileTitle", "dialog:ExportPassConfirmTitle", "dialog:ExportPassTitle"),
	because("step of the import", "import/file", "import/passphrase", "import/mode", "import/preview", "import/result",
		"import/approve", "import/delete", "dialog:ImportFileTitle"),
	because("update of the program", "settings/update", "choose/version", "dialog:AskUpdate", "dialog:AskVersion",
		"dialog:AskRestore", "dialog:AskRestart"),
	because("self-test of this machine", "settings/self-test", "settings/self-test/run"),
	because("overlay of the editor", "info", "command", "actions"),
)

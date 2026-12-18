package tui

import (
	"slices"

	"github.com/castrowithcee/qatlas-kit/helppages"
)

// helpMissing are the screens that have no help page yet, each with the reason. The list only shrinks: a
// page for an entry, or an entry for a screen that is gone, fails TestHelpPagesCoverTheScreens.
func helpMissing() []helppages.MissingPage {
	return slices.Concat(missingSetup, missingVault, missingOperation)
}

// because excuses screens with one reason.
func because(reason string, screens ...string) []helppages.MissingPage {
	out := make([]helppages.MissingPage, len(screens))
	for i, screen := range screens {
		out[i] = helppages.MissingPage{Screen: screen, Reason: reason}
	}
	return out
}

// missingSetup: the guided setup, services, credentials, connections, defaults and the choices they lead to.
var missingSetup = slices.Concat(
	because("step of the guided setup", "setup/provider", "setup/service", "setup/credential", "setup/scope",
		"setup/access", "setup/summary"),
	because("area and tabs of the library", "library", "library/services", "library/credentials"),
	because("list of services", "library/services/list", "library/services/empty", "library/services/form",
		"library/services/detail"),
	because("list of credentials", "library/credentials/list", "library/credentials/empty", "library/credentials/form",
		"library/credentials/detail"),
	because("form of a payload secret", "library/credentials/payload"),
	because("area of the connections", "connections"),
	because("list of connections", "connections/list", "connections/empty", "connections/form", "connections/detail"),
	because("defaults of the connections", "settings/defaults", "settings/defaults/list", "settings/defaults/empty",
		"settings/defaults/form"),
	because("table of providers", "choose/provider"),
	because("picker of the tools of a connection", "choose/tools"),
	because("list of targets of a connection", "targets", "targets/add", "targets/pick", "targets/edit", "targets/labels"),
	because("list of paths of a connection", "paths", "dialog:PathAddTitle", "dialog:PathAddDirTitle",
		"dialog:PathEditTitle", "dialog:PathEditDirTitle", "dialog:AskRemovePath"),
	because("question before a target is removed", "dialog:AskRemoveTarget"),
	because("dry run of a rename", "rename", "findings", "dialog:AskRename"),
	because("question before a profile replaces the ticks", "dialog:AskProfile"),
	because("result of a connection test", "dialog:ConnTestTitle"),
)

// missingVault: the vault, its passphrase dialogs, tokens and approvals.
var missingVault = slices.Concat(
	because("settings of the vault", "settings/vault", "dialog:AskDecrypt", "dialog:AskKeepUnlocked", "dialog:AskLock",
		"dialog:AskTakeover", "dialog:VaultConfirmTitle", "dialog:VaultCurrentTitle", "dialog:VaultEncryptingTitle",
		"dialog:VaultNewTitle", "dialog:VaultOfferTitle", "dialog:UnlockTitle"),
	because("migration of a credentials file into the vault", "dialog:AskMigrate", "dialog:AskMigrateDelete",
		"dialog:MigratePassphraseTitle"),
	because("entry of a secret and of the admin passphrase", "dialog:SecretTitle", "dialog:AskRemoveSecret",
		"dialog:AdminTitleSave", "dialog:AdminTitleUnlock"),
	because("area of the access", "access"),
	because("list of agent tokens", "access/tokens", "access/tokens/list", "access/tokens/empty", "access/tokens/form",
		"access/tokens/detail", "dialog:AskRevoke"),
	because("list of approvals", "access/approvals", "access/approvals/list", "access/approvals/empty",
		"access/approvals/detail", "dialog:AskApproveAll"),
)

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

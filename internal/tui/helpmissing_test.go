package tui

import (
	"slices"

	"github.com/castrowithcee/qatlas-kit/helppages"
)

// helpMissing are the screens that have no help page yet, each with the reason. The list only shrinks: a
// page for an entry, or an entry for a screen that is gone, fails TestHelpPagesCoverTheScreens.
func helpMissing() []helppages.MissingPage {
	return missingVault
}

// because excuses screens with one reason.
func because(reason string, screens ...string) []helppages.MissingPage {
	out := make([]helppages.MissingPage, len(screens))
	for i, screen := range screens {
		out[i] = helppages.MissingPage{Screen: screen, Reason: reason}
	}
	return out
}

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

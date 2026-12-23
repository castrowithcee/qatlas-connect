package tui

import "strings"

// Texts of a vault an earlier release left without a passphrase, kept apart from the large catalogs.
const (
	tVaultPassphraseLater textID = "VaultPassphraseLater"
	tFindVaultNoPhrase    textID = "FindVaultNoPhrase"
	tSecretNoPassphrase   textID = "SecretNoPassphrase"
	tVaultEarlierKept     textID = "VaultEarlierKept"
)

func init() {
	for id, texts := range map[textID]string{
		tVaultPassphraseLater: "nothing changed; without a passphrase the vault hands out and stores no secret|Nichts geändert. Ohne Passphrase gibt der Tresor keine Secrets heraus und speichert keine",
		tFindVaultNoPhrase:    "The vault has no passphrase yet, so nothing in it is read; {lock} sets one.|Der Tresor hat noch keine Passphrase, daher wird nichts daraus gelesen. {lock} setzt sie.",
		tVaultEarlierKept:     "%s keeps the earlier encrypted vault that lay beside it. Its earlier passphrase still opens it|In %s liegt der frühere verschlüsselte Tresor, der daneben lag. Seine frühere Passphrase öffnet ihn weiterhin",
		tSecretNoPassphrase:   "no vault passphrase|Tresor ohne Passphrase",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

package tui

import "strings"

// Texts of the proxy settings of the vault, kept apart from the large catalogs.
const (
	tVaultProxyHint              textID = "VaultProxyHint"
	tVaultProxyDetail            textID = "VaultProxyDetail"
	tVaultProxyExceptionsHint    textID = "VaultProxyExceptionsHint"
	tVaultProxyExceptionsDetail  textID = "VaultProxyExceptionsDetail"
	tVaultEnvironmentProxyHint   textID = "VaultEnvironmentProxyHint"
	tVaultEnvironmentProxyDetail textID = "VaultEnvironmentProxyDetail"
)

func init() {
	for id, texts := range map[textID]string{
		tVaultProxyHint: "your own proxy for calls with a secret of this vault; empty: none|Eigener Proxy für Aufrufe mit einem Secret aus diesem Tresor, leer: keiner",
		tVaultProxyDetail: "the address of your own proxy, an http, https or socks5 URL such as http://proxy.example:3128; a stored password is shown masked and stays while the row is left as it is. It excludes the environment proxy. Stored in the encrypted vault, saved with {save}|" +
			"Die Adresse des eigenen Proxys als http-, https- oder socks5-URL wie http://proxy.example:3128. Ein gespeichertes Passwort erscheint maskiert und bleibt, solange die Zeile unverändert ist. Schließt den Proxy der Umgebung aus. Im verschlüsselten Tresor gespeichert, {save} speichert",
		tVaultProxyExceptionsHint: "addresses the proxy is not used for, like NO_PROXY|Adressen ohne den Proxy, geschrieben wie NO_PROXY",
		tVaultProxyExceptionsDetail: "addresses your own proxy is not used for, written like NO_PROXY, such as .intern.example,10.0.0.0/8; only with a proxy address. Stored in the encrypted vault, saved with {save}|" +
			"Adressen, für die der eigene Proxy nicht gilt, geschrieben wie NO_PROXY, etwa .intern.example,10.0.0.0/8. Nur zusammen mit einer Proxy-Adresse. Im verschlüsselten Tresor gespeichert, {save} speichert",
		tVaultEnvironmentProxyHint: "on: calls with a secret of this vault use the proxy the environment names|an: Aufrufe mit einem Secret aus diesem Tresor nutzen den Proxy der Umgebung",
		tVaultEnvironmentProxyDetail: "off, the default: calls with a secret of this vault do not use the proxy the environment names. on: that protection is off and they use it. It excludes your own proxy address. Stored in the encrypted vault, saved with {save}|" +
			"Voreinstellung aus: Aufrufe mit einem Secret aus diesem Tresor nutzen den Proxy der Umgebung nicht. An: Dieser Schutz ist abgeschaltet und sie nutzen ihn. Schließt eine eigene Proxy-Adresse aus. Im verschlüsselten Tresor gespeichert, {save} speichert",
		labelID(proxyLabel):                                 "proxy|Proxy",
		labelID(proxyExceptionsLabel):                       "proxy exceptions|Proxy-Ausnahmen",
		labelID(environmentProxyLabel):                      "environment proxy|Proxy der Umgebung",
		valueID(environmentProxyLabel, environmentProxyOn):  "on|an",
		valueID(environmentProxyLabel, environmentProxyOff): "off|aus",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

package tui

import "strings"

// Texts of the certificates row of the service form, kept apart from the large catalogs.
const (
	tFormCertsHint         textID = "FormCertsHint"
	tFormCertsDetail       textID = "FormCertsDetail"
	tFormCertsUnreadable   textID = "FormCertsUnreadable"
	tFormCertsCount        textID = "FormCertsCount"
	tFormCertsEntry        textID = "FormCertsEntry"
	tFormCertsRemoved      textID = "FormCertsRemoved"
	tFormCertsTitle        textID = "FormCertsTitle"
	tFormCertsQuestion     textID = "FormCertsQuestion"
	tFormCertsConsequence  textID = "FormCertsConsequence"
	tFormCertsNothingTyped textID = "FormCertsNothingTyped"
	tFormCertsInvalid      textID = "FormCertsInvalid"
	tFormCertsSet          textID = "FormCertsSet"
)

func init() {
	for id, texts := range map[textID]string{
		labelID(certsLabel):    "certificates|Zertifikate",
		tFormCertsHint:         "CA certificates of the service, pasted or loaded from a file (PEM)|CA-Zertifikate des Service, eingefügt oder aus einer Datei geladen (PEM)",
		tFormCertsDetail:       "extra CA certificates trusted for this service's address, besides the operating system's; paste the PEM text or give a file. Setting, changing or removing them needs a new approval of the service's connections.|zusätzliche CA-Zertifikate, denen die Adresse dieses Service vertraut wird, neben denen des Betriebssystems. PEM-Text einfügen oder Datei angeben. Setzen, Ändern und Entfernen braucht eine neue Freigabe der Connections des Service.",
		tFormCertsUnreadable:   "unreadable|nicht lesbar",
		tFormCertsCount:        "%d certificate(s)|%d Zertifikat(e)",
		tFormCertsEntry:        "%s, issued by %s, expires %s, SHA-256 %s|%s, ausgestellt von %s, läuft ab am %s, SHA-256 %s",
		tFormCertsRemoved:      "certificates removed, F2 saves|Zertifikate entfernt, F2 speichert",
		tFormCertsTitle:        "CA certificates|CA-Zertifikate",
		tFormCertsQuestion:     "Paste the PEM text of the certificates, or enter the path of a file that holds them.|PEM-Text der Zertifikate einfügen oder den Pfad einer Datei eingeben, die sie enthält.",
		tFormCertsConsequence:  "Trusted for this service's address only. Its connections need a new approval.|Gilt nur für die Adresse dieses Service. Seine Connections brauchen eine neue Freigabe.",
		tFormCertsNothingTyped: "nothing was typed, so nothing was set|nichts eingegeben, daher nichts gesetzt",
		tFormCertsInvalid:      "The certificates %v|Die Zertifikate %v",
		tFormCertsSet:          "certificates set, F2 saves|Zertifikate gesetzt, F2 speichert",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

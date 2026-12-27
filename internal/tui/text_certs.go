package tui

import "strings"

// Texts of the certificates of a service: its form row, the question before saving, and the approvals.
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

	tCertTrustTitle       textID = "CertTrustTitle"
	tCertTrustQuestion    textID = "CertTrustQuestion"
	tCertTrustQuestions   textID = "CertTrustQuestions"
	tCertTrustConsequence textID = "CertTrustConsequence"
	tCertTrustIssuer      textID = "CertTrustIssuer"
	// tCertTrustConsequenceNext stands where no connection is there to name.
	tCertTrustConsequenceNext textID = "CertTrustConsequenceNext"

	tApprovalCertsTrusted    textID = "ApprovalCertsTrusted"
	tApprovalCertsGone       textID = "ApprovalCertsGone"
	tApprovalCertsUnreadable textID = "ApprovalCertsUnreadable"
	tApprovalCertsOpen       textID = "ApprovalCertsOpen"
	tApprovalNewCerts        textID = "ApprovalNewCerts"
)

func init() {
	for id, texts := range map[textID]string{
		wordID(certsLabel):     "certificates|Zertifikate",
		labelID(certsLabel):    "certificates|Zertifikate",
		tFormCertsHint:         "extra trusted certificates, pasted or from a file|zusätzlich vertraute Zertifikate, eingefügt oder aus einer Datei",
		tFormCertsDetail:       "extra certificates trusted for this service's address, besides those of the operating system. Paste the text or give a file. Where a connection reads its secret from the encrypted vault, saving asks once whether you trust them; after removing them, approve the connection again.|zusätzliche Zertifikate, denen für die Adresse dieses Service vertraut wird, neben denen des Betriebssystems. Text einfügen oder Datei angeben. Liest eine Connection ihr Secret aus dem verschlüsselten Tresor, fragt das Speichern einmal, ob du ihnen vertraust. Nach dem Entfernen gibst du die Connection neu frei.",
		tFormCertsUnreadable:   "unreadable|nicht lesbar",
		tFormCertsCount:        "%d certificate(s)|%d Zertifikat(e)",
		tFormCertsEntry:        "%s, issued by %s, expires %s, SHA-256 %s|%s, ausgestellt von %s, läuft ab am %s, SHA-256 %s",
		tFormCertsRemoved:      "certificates removed, {save} saves|Zertifikate entfernt, {save} speichert",
		tFormCertsTitle:        "Certificates|Zertifikate",
		tFormCertsQuestion:     "Paste the text of the certificate, which starts with BEGIN CERTIFICATE, or enter the path of a file that holds it.|Text des Zertifikats einfügen, der mit BEGIN CERTIFICATE beginnt, oder den Pfad einer Datei eingeben, die es enthält.",
		tFormCertsConsequence:  "Trusted for this service's address only, once the form is saved.|Gilt nur für die Adresse dieses Service, sobald das Formular gespeichert ist.",
		tFormCertsNothingTyped: "nothing was typed, so nothing was set|nichts eingegeben, daher nichts gesetzt",
		tFormCertsInvalid:      "The certificates %v|Nicht als Zertifikat angenommen. Meldung: %v",
		tFormCertsSet:          "certificates set, {save} saves|Zertifikate gesetzt, {save} speichert",

		tCertTrustTitle:           "Trust the certificate|Zertifikat vertrauen",
		tCertTrustQuestion:        "Do you trust this certificate for %s?|Vertraust du diesem Zertifikat für %s?",
		tCertTrustQuestions:       "Do you trust these %d certificates for %s?|Vertraust du diesen %d Zertifikaten für %s?",
		tCertTrustConsequence:     "Agree only if it comes from your own device or from someone you trust. These connections then use it and are approved: %s|Stimme nur zu, wenn es von deinem eigenen Gerät oder von jemandem stammt, dem du vertraust. Diese Connections nutzen es dann und sind freigegeben: %s",
		tCertTrustConsequenceNext: "Agree only if it comes from your own device or from someone you trust. The connections you set up next for this service then use it.|Stimme nur zu, wenn es von deinem eigenen Gerät oder von jemandem stammt, dem du vertraust. Die Connections, die du als Nächstes für diesen Service einrichtest, nutzen es dann.",
		tCertTrustIssuer:          "Certificate issued by %s, valid until %s|Zertifikat ausgestellt von %s, gültig bis %s",

		tApprovalCertsTrusted:    "%s is also trusted with a certificate issued by: %s|für %s gilt zusätzlich ein Zertifikat, ausgestellt von: %s",
		tApprovalCertsGone:       "%s is trusted with the operating system's certificates only|für %s gelten nur noch die Zertifikate des Betriebssystems",
		tApprovalCertsUnreadable: "the extra certificates for %s cannot be read|die zusätzlichen Zertifikate für %s sind nicht lesbar",
		tApprovalNewCerts:        "new connection that trusts extra certificates, not yet approved|neue Connection, die zusätzlichen Zertifikaten vertraut, noch nicht freigegeben",
		tApprovalCertsOpen:       "; %s stays open until you approve the changed certificates in %s|; %s bleibt offen, bis du die geänderten Zertifikate unter %s freigibst",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

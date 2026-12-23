package tui

// Texts of the certificate check before connections are approved, kept apart from the large catalogs.
const (
	tCertCheckPassed         textID = "CertCheckPassed"
	tCertCheckLeftOpen       textID = "CertCheckLeftOpen"
	tCertCheckUnread         textID = "CertCheckUnread"
	tCertCheckOther          textID = "CertCheckOther"
	tCertCheckExpired        textID = "CertCheckExpired"
	tCertCheckNotYetValid    textID = "CertCheckNotYetValid"
	tCertCheckWrongName      textID = "CertCheckWrongName"
	tCertCheckUnusable       textID = "CertCheckUnusable"
	tCertCheckPublicAddress  textID = "CertCheckPublicAddress"
	tCertCheckNotNeeded      textID = "CertCheckNotNeeded"
	tCertCheckTest           textID = "CertCheckTest"
	tCertCheckApprovals      textID = "CertCheckApprovals"
	tCertCheckPlainHTTP      textID = "CertCheckPlainHTTP"
	tCertCheckRetry          textID = "CertCheckRetry"
	tCertCheckUseHTTPS       textID = "CertCheckUseHTTPS"
	tCertCheckOnlyApproval   textID = "CertCheckOnlyApproval"
	tCertCheckRemove         textID = "CertCheckRemove"
	tCertCheckRemoveUnneeded textID = "CertCheckRemoveUnneeded"
	tCertCheckRemoveOther    textID = "CertCheckRemoveOther"
)

func init() {
	for id, texts := range map[textID][2]string{
		tCertCheckPassed: {"checked the certificate at %s",
			"Zertifikat geprüft bei %s"},
		tCertCheckLeftOpen: {"%s stays open (%s): %s Next: %s",
			"%s bleibt offen (%s): %s Nächster Schritt: %s"},
		tCertCheckUnread: {"the device could not be reached, so its certificate was not checked.",
			"Das Gerät war nicht erreichbar, sein Zertifikat wurde deshalb nicht geprüft."},
		tCertCheckOther: {"the device does not match the stored certificate.",
			"Das Gerät passt nicht zum hinterlegten Zertifikat."},
		tCertCheckExpired: {"the certificate of the device has expired.",
			"Das Zertifikat des Geräts ist abgelaufen."},
		tCertCheckNotYetValid: {"the certificate of the device is not valid yet.",
			"Das Zertifikat des Geräts gilt noch nicht."},
		tCertCheckWrongName: {"the certificate of the device was not made for this address.",
			"Das Zertifikat des Geräts wurde nicht für diese Adresse ausgestellt."},
		tCertCheckUnusable: {"the certificate of the device cannot be used.",
			"Das Zertifikat des Geräts ist nicht verwendbar."},
		tCertCheckPublicAddress: {"the address is not only in your own network.",
			"Die Adresse liegt nicht ausschließlich in deinem eigenen Netz."},
		tCertCheckNotNeeded: {"the device is trusted anyway, so the extra certificate is not needed.",
			"Dem Gerät wird auch so vertraut, das zusätzliche Zertifikat ist also überflüssig."},
		tCertCheckTest: {"test the connection",
			"Teste die Connection"},
		tCertCheckApprovals: {"check it under Approvals",
			"Prüfe sie unter Freigaben"},
		tCertCheckPlainHTTP: {"the address uses http, so no certificate is checked at all.",
			"Die Adresse verwendet http, dabei wird gar kein Zertifikat geprüft."},
		tCertCheckRetry: {"switch the device on, then run 'qconnect vault approve' again",
			"Schalte das Gerät ein und führe dann erneut 'qconnect vault approve' aus"},
		tCertCheckUseHTTPS: {"use an https address for the service or remove its certificate",
			"Trage beim Service eine https-Adresse ein oder entferne sein Zertifikat"},
		tCertCheckOnlyApproval: {"The certificate matches, but %s still waits for your approval. Next: open Access, then Approvals",
			"Das Zertifikat passt, aber %s wartet noch auf deine Freigabe. Nächster Schritt: Öffne Zugriff, dann Freigaben"},
		tCertCheckRemove: {"open the service in Library, remove its certificates and save, then approve under Approvals",
			"Öffne den Service in der Bibliothek, entferne seine Zertifikate und speichere, dann gib unter Freigaben frei"},
		tCertCheckRemoveUnneeded: {"%s still waits: the device is trusted anyway, so the extra certificate is not needed. Next: open the service in Library, remove its certificates in the row certificates and save, then approve under Approvals",
			"%s wartet noch: Dem Gerät wird auch so vertraut, das zusätzliche Zertifikat ist also überflüssig. Nächster Schritt: Öffne den Service in der Bibliothek, entferne seine Zertifikate in der Zeile Zertifikate und speichere, dann gib unter Freigaben frei"},
		tCertCheckRemoveOther: {"%s still waits: one of the stored certificates does not belong to this device. Next: open the service in Library, remove its certificates in the row certificates and save, approve under Approvals, then test the connection again",
			"%s wartet noch: Eines der hinterlegten Zertifikate gehört nicht zu diesem Gerät. Nächster Schritt: Öffne den Service in der Bibliothek, entferne seine Zertifikate in der Zeile Zertifikate und speichere, gib unter Freigaben frei, dann teste die Connection erneut"},
	} {
		textEN[id], textDE[id] = texts[0], texts[1]
	}
}

package tui

import "strings"

// Texts of the question about an own device and of what stands in its place (see devicetrust.go).
const (
	tDeviceTitle            textID = "DeviceTitle"
	tDeviceQuestion         textID = "DeviceQuestion"
	tDeviceExplained        textID = "DeviceExplained"
	tDeviceChangedQuestion  textID = "DeviceChangedQuestion"
	tDeviceChangedExplained textID = "DeviceChangedExplained"
	tDeviceCancelled        textID = "DeviceCancelled"
	tDeviceSaved            textID = "DeviceSaved"
	tDeviceConflict         textID = "DeviceConflict"
	tDeviceNotOwn           textID = "DeviceNotOwn"
	tDeviceExpired          textID = "DeviceExpired"
	tDeviceNotYetValid      textID = "DeviceNotYetValid"
	tDeviceWrongName        textID = "DeviceWrongName"
	tDeviceChangedNote      textID = "DeviceChangedNote"
	tDeviceNoName           textID = "DeviceNoName"
	tDeviceUnusable         textID = "DeviceUnusable"
	tDeviceUnknown          textID = "DeviceUnknown"
	tDeviceUnread           textID = "DeviceUnread"
)

func init() {
	for id, texts := range map[textID]string{
		tDeviceTitle:            "Your own device|Eigenes Gerät",
		tDeviceQuestion:         "Is this your own device?|Ist das dein eigenes Gerät?",
		tDeviceExplained:        "%s identifies itself with a certificate it issued itself. That is normal for your own devices at home. If you do not run the device yourself, cancel.|%s weist sich mit einem selbst ausgestellten Zertifikat aus. Bei eigenen Geräten zu Hause ist das normal. Betreibst du das Gerät nicht selbst, brich ab.",
		tDeviceChangedQuestion:  "The certificate of %s has changed. Is this your own device?|Das Zertifikat von %s hat sich geändert. Ist das dein eigenes Gerät?",
		tDeviceChangedExplained: "%s now identifies itself with another certificate than before, for example after an update or a new setup of the device. A yes replaces the previous one. If you do not run the device yourself, cancel.|%s weist sich jetzt mit einem anderen Zertifikat aus als bisher, zum Beispiel nach einem Update oder einer Neueinrichtung des Geräts. Ein Ja ersetzt das bisherige. Betreibst du das Gerät nicht selbst, brich ab.",
		tDeviceCancelled:        "Cancelled. Nothing was changed and the connection stays refused|Abgebrochen. Nichts wurde geändert und die Verbindung bleibt abgelehnt",
		tDeviceSaved:            "%s is now trusted as your own device|%s gilt jetzt als dein eigenes Gerät",
		tDeviceConflict:         "The settings changed in the meantime. Nothing was saved. Try the connection again|Die Einstellungen haben sich inzwischen geändert. Nichts wurde gespeichert. Versuche die Verbindung erneut",

		tDeviceNotOwn:      "The secure connection to %s could not be confirmed. Maybe not the right server answers there. This is no address of a device of your own, so the connection stays refused. Check the address of the service.|Die sichere Verbindung zu %s ließ sich nicht bestätigen. Vielleicht antwortet dort nicht der richtige Server. Das ist keine Adresse eines eigenen Geräts, deshalb bleibt die Verbindung abgelehnt. Prüfe die Adresse des Service.",
		tDeviceExpired:     "The certificate of %s expired on %s. Renew it on the device, then try again.|Das Zertifikat von %s ist am %s abgelaufen. Erneuere es auf dem Gerät und versuche es dann erneut.",
		tDeviceNotYetValid: "The certificate of %s is valid only from %s. Check the date and time on this computer and on the device, then try again.|Das Zertifikat von %s gilt erst ab dem %s. Prüfe Datum und Uhrzeit auf diesem Computer und auf dem Gerät und versuche es dann erneut.",
		tDeviceWrongName:   "The certificate does not apply to %s but to: %s. If one of these is the address of your own device, enter it at the service, then try again. If you do not know them, change nothing.|Das Zertifikat gilt nicht für %s, sondern für: %s. Ist eine davon die Adresse deines eigenen Geräts, trage sie beim Service ein und versuche es dann erneut. Kennst du sie nicht, ändere nichts.",
		tDeviceChangedNote: "The certificate of %s has changed.|Das Zertifikat von %s hat sich geändert.",
		tDeviceNoName:      "The certificate of %s names no address it applies to. Create a new one on the device that names %s, then try again.|Das Zertifikat von %s nennt keine Adresse, für die es gilt. Erstelle auf dem Gerät ein neues, das %s nennt, und versuche es dann erneut.",
		tDeviceUnusable:    "The certificate of %s cannot be used for a secure connection. Create a new one on the device, then try again.|Das Zertifikat von %s taugt nicht für eine sichere Verbindung. Erstelle auf dem Gerät ein neues und versuche es dann erneut.",
		tDeviceUnknown:     "%s identifies itself with a certificate it issued itself. Try again to confirm that this is your own device.|%s weist sich mit einem selbst ausgestellten Zertifikat aus. Versuche es erneut, um zu bestätigen, dass es dein eigenes Gerät ist.",
		tDeviceUnread:      "The secure connection to %s failed; check the server certificate and URL, then try again.|Die sichere Verbindung zu %s ist fehlgeschlagen. Prüfe die Adresse des Service und das Zertifikat des Servers und versuche es dann erneut.",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

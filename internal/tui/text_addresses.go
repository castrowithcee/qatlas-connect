package tui

import "github.com/castrowithcee/qatlas-connect/internal/manage"

// Texts of the rows, summaries and questions about the addresses of a service, kept apart from the large
// catalogs.
const (
	tAddressPortHint      textID = "AddressPortHint"
	tAddressPortDetail    textID = "AddressPortDetail"
	tAddressFormHint      textID = "AddressFormHint"
	tAddressFormDetail    textID = "AddressFormDetail"
	tAddressMissing       textID = "AddressMissing"
	tAddressInvalid       textID = "AddressInvalid"
	tAddressHostIsURL     textID = "AddressHostIsURL"
	tAddressHostHasPort   textID = "AddressHostHasPort"
	tAddressHostHasPath   textID = "AddressHostHasPath"
	tAddressPortInvalid   textID = "AddressPortInvalid"
	tAddressNamed         textID = "AddressNamed"
	tAddressPartDeclined  textID = "AddressPartDeclined"
	tAddressSummaryOfName textID = "AddressSummaryOfName"
	tAddressSecretGoes    textID = "AddressSecretGoes"
	tAddressSecretShort   textID = "AddressSecretShort"
	tAddressImportLine    textID = "AddressImportLine"

	tDeviceAllAddresses       textID = "DeviceAllAddresses"
	tDeviceAnotherCertificate textID = "DeviceAnotherCertificate"
	tDeviceCertNew            textID = "DeviceCertNew"
	tDeviceCertKept           textID = "DeviceCertKept"
	tDeviceChangedOneAddress  textID = "DeviceChangedOneAddress"
)

func init() {
	for id, texts := range map[textID][2]string{
		tAddressPortHint:   {"the port your provider names", "der Port, den dein Anbieter nennt"},
		tAddressPortDetail: {"the port your provider names. It starts with the usual one for the encryption", "der Port, den dein Anbieter nennt. Vorbelegt ist der zur Verschlüsselung übliche"},
		tAddressFormHint:   {"how the connection is encrypted", "wie die Verbindung verschlüsselt wird"},
		tAddressFormDetail: {"how the connection is encrypted, as your provider names it. There is no connection without encryption", "wie die Verbindung verschlüsselt wird, so wie dein Anbieter es nennt. Ohne Verschlüsselung gibt es keine Verbindung"},
		tAddressMissing:    {"Enter the server name", "Trage den Servernamen ein"},
		tAddressInvalid: {"This is not a server name. Enter only the name or IP address, without user name or other additions",
			"Das ist kein Servername. Trage nur den Namen oder die IP-Adresse ein, ohne Benutzernamen oder andere Zusätze"},
		tAddressHostIsURL: {"Enter only the server name, without a scheme such as the one before ://",
			"Trage nur den Servernamen ein, ohne den Teil vor ://"},
		tAddressHostHasPort:   {"Enter the port in the port row, not after the server name", "Trage den Port in der Zeile Port ein, nicht hinter dem Servernamen"},
		tAddressHostHasPath:   {"Enter only the server name, without anything after it", "Trage nur den Servernamen ein, ohne etwas dahinter"},
		tAddressPortInvalid:   {"The port is a number from 1 to 65535", "Der Port ist eine Zahl von 1 bis 65535"},
		tAddressNamed:         {"%s (%s)", "%s (%s)"},
		tAddressPartDeclined:  {"Cancelled for one address. The addresses you confirmed stay trusted", "Für eine Adresse abgebrochen. Die bestätigten Adressen bleiben vertraut"},
		tAddressSummaryOfName: {"%s: %s", "%s: %s"},
		tAddressImportLine:    {"          address %s", "          Adresse %s"},
		tAddressSecretShort:   {"Secret: %s", "Secret: %s"},
		tAddressSecretGoes:    {"%s sends your secret to %s", "%s sendet dein Secret an %s"},
		tDeviceAnotherCertificate: {"The service already trusts a certificate. %s shows another one. If you do not run the device yourself, cancel.",
			"Der Service vertraut schon einem Zertifikat. %s zeigt ein anderes. Betreibst du das Gerät nicht selbst, brich ab."},
		tDeviceCertNew:  {"New, shown by this address now:", "Neu, zeigt diese Adresse jetzt:"},
		tDeviceCertKept: {"Kept, already trusted:", "Behalten, schon vertraut:"},
		tDeviceAllAddresses: {"After a yes the service trusts this device at all of its addresses: %s",
			"Nach einem Ja vertraut der Service diesem Gerät an allen seinen Adressen: %s"},
		tDeviceChangedOneAddress: {"%s now identifies itself with another certificate than before, for example after an update or a new setup of the device. If you do not run the device yourself, cancel.",
			"%s weist sich jetzt mit einem anderen Zertifikat aus als bisher, zum Beispiel nach einem Update oder einer Neueinrichtung des Geräts. Betreibst du das Gerät nicht selbst, brich ab."},

		labelID("port"):       {"port", "Port"},
		labelID("encryption"): {"encryption", "Verschlüsselung"},
		labelID("server"):     {"server", "Server"},

		valueID("encryption", "https"):         {"Encrypted from the start of the connection (TLS)", "Verschlüsselt ab Verbindungsbeginn (TLS)"},
		valueID("encryption", "imaps"):         {"Encrypted from the start of the connection (TLS)", "Verschlüsselt ab Verbindungsbeginn (TLS)"},
		valueID("encryption", "smtps"):         {"Encrypted from the start of the connection (TLS)", "Verschlüsselt ab Verbindungsbeginn (TLS)"},
		valueID("encryption", "imap+starttls"): {"Encrypted after STARTTLS (required)", "Verschlüsselt nach STARTTLS (Pflicht)"},
		valueID("encryption", "smtp+starttls"): {"Encrypted after STARTTLS (required)", "Verschlüsselt nach STARTTLS (Pflicht)"},
	} {
		textEN[id], textDE[id] = texts[0], texts[1]
	}
}

// importAddressLines names the addresses a service of the plan sends a secret to.
func (m *Model) importAddressLines(plan *manage.ImportPlan, e manage.ImportEntry) []string {
	if addresses := plan.EntryAddresses(e); addresses != "" {
		return []string{tr(tAddressImportLine, m.redactor.Apply(addresses))}
	}
	return nil
}

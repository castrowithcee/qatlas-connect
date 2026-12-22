package tui

// Texts about changes of the configuration file made by other programs, kept apart from the large catalogs.
const (
	tForeignPending     textID = "ForeignPending"
	tForeignUnreadable  textID = "ForeignUnreadable"
	tForeignNotApproved textID = "ForeignNotApproved"
)

func init() {
	for id, texts := range map[textID][2]string{
		tForeignPending: {
			"%s changed outside this editor. It is reloaded once you finish here",
			"%s wurde außerhalb dieses Editors geändert. Neu geladen wird nach Abschluss dieser Eingabe",
		},
		tForeignUnreadable: {
			"%s changed outside this editor and cannot be read: %v",
			"%s wurde außerhalb dieses Editors geändert und ist nicht lesbar: %v",
		},
		tForeignNotApproved: {
			"%s changed outside this editor and was reloaded. Check what is still open and approve again",
			"%s wurde außerhalb dieses Editors geändert und neu geladen. Offene Einträge prüfen und erneut freigeben",
		},
	} {
		textEN[id], textDE[id] = texts[0], texts[1]
	}
}

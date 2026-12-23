package tui

import "strings"

// Texts of the custom duration of the active-for row, kept apart from the large catalogs.
const (
	tActiveCustomHint    textID = "ActiveCustomHint"
	tActiveCustomDetail  textID = "ActiveCustomDetail"
	tActiveCustomInvalid textID = "ActiveCustomInvalid"
	tActiveUnreadable    textID = "ActiveUnreadable"
)

func init() {
	for id, texts := range map[textID]string{
		tActiveCustomHint:                        "a duration such as 45m, 2h30m or 3d|eine Dauer wie 45m, 2h30m oder 3d",
		tActiveCustomDetail:                      "a duration of days (d), hours (h) and minutes (m), alone or combined, such as 45m, 2h30m or 3d; it counts from saving|eine Dauer aus Tagen (d), Stunden (h) und Minuten (m), allein oder kombiniert, etwa 45m, 2h30m oder 3d. Sie zählt ab dem Speichern",
		tActiveCustomInvalid:                     "%q is not a duration: use positive days, hours and minutes such as 45m, 2h30m or 3d, at most 36500 of each|%q ist keine Dauer: Erlaubt sind positive Tage, Stunden und Minuten wie 45m, 2h30m oder 3d, je höchstens 36500",
		tActiveUnreadable:                        "unreadable: %s|nicht lesbar: %s",
		labelID(customDurationLabel):             "custom duration|Eigene Dauer",
		valueID(activeForLabel, activeForCustom): "custom|eigene",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

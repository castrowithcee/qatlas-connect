package tui

import "strings"

const (
	tImLineTakesStored textID = "ImLineTakesStored"
	tImLineUnchecked   textID = "ImLineUnchecked"
)

func init() {
	for id, texts := range map[textID]string{
		tImLineTakesStored: "takes     over the secret already stored here: %s|übernimmt     Secret, das hier schon gespeichert ist: %s",
		tImLineUnchecked:   "unchecked could not check for a secret stored here: %s|ungeprüft     ob hier ein Secret gespeichert ist, ließ sich nicht prüfen: %s",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

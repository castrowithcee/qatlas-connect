package tui

import "strings"

// Texts of the choice after accepting a request, kept apart from the large catalogs.
const (
	tRequestChoiceList      textID = "RequestChoiceList"
	tRequestOptLasting      textID = "RequestOptLasting"
	tRequestLastingFollow   textID = "RequestLastingFollow"
	tRequestOptTemporary    textID = "RequestOptTemporary"
	tRequestTemporaryFollow textID = "RequestTemporaryFollow"
	tRequestUncovered       textID = "RequestUncovered"
	tRequestAndMore         textID = "RequestAndMore"
	tRequestMoreTools       textID = "RequestMoreTools"
	tRequestLimitTitle      textID = "RequestLimitTitle"
	tRequestLimitUntil      textID = "RequestLimitUntil"
	tRequestLimitRest       textID = "RequestLimitRest"
)

func init() {
	for id, texts := range map[textID]string{
		tRequestChoiceList:      "Choose how long this connection offers the ticked tools.|Wählen, wie lange diese Connection die angehakten Tools anbietet.",
		tRequestOptLasting:      "Permanently|Dauerhaft",
		tRequestLastingFollow:   "The tools join the tools list of the connection.|Die Tools kommen in die Toolliste der Connection.",
		tRequestOptTemporary:    "For a limited time|Auf Zeit",
		tRequestTemporaryFollow: "Choose the duration next. Then the tools are refused again.|Dauer als Nächstes wählen. Danach sind die Tools wieder gesperrt.",
		tRequestUncovered:       "Not included: %s. A request has to name such a tool by its exact ID.|Nicht dabei: %s. Eine Anfrage muss ein solches Tool mit seiner genauen ID nennen.",
		tRequestAndMore:         " and %d more| und %d weitere",
		tRequestMoreTools:       "and %d more|und %d weitere",
		tRequestLimitTitle:      "Accept the request for %s for a limited time|Anfrage für %s auf Zeit annehmen",
		tRequestLimitUntil:      "This connection offers these tools for %s. If you accept now, that is until %s.|Diese Connection bietet diese Tools für %s an. Nimmst du jetzt an, ist das bis %s.",
		tRequestLimitRest:       "After that they are refused again by themselves. Every other tool stays as it is.|Danach sind sie von selbst wieder gesperrt. Alle anderen Tools bleiben unverändert.",
	} {
		pair := strings.SplitN(texts, "|", 2)
		textEN[id], textDE[id] = pair[0], pair[1]
	}
}

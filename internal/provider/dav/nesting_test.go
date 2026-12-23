package dav

import (
	"strings"
	"testing"
)

// The iCalendar decoder recurses once per nested component and has no limit of its own. The bound of an answer
// is what keeps it from overflowing the stack, which nothing can recover.
func TestTheDeepestAnswerDoesNotOverflowTheStack(t *testing.T) {
	const begin = "BEGIN:A\r\n"
	data := "BEGIN:VCALENDAR\r\n" + strings.Repeat(begin, MaxResponseBytes/len(begin))
	err := Server{Name: "server", Generic: true}.requireKind("change event", eventKind, []byte(data))
	if err == nil {
		t.Fatal("a calendar without an end was accepted")
	}
}

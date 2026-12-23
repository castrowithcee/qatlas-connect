package telegram

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

func TestChecklistParseModes(t *testing.T) {
	chat := businessRef("business/b1", "777")
	for tool, extra := range map[string]string{"checklists.send": "", "checklists.edit": `"message_id":7,`} {
		args := func(titleMode, taskMode string) string {
			return `{"business":"b1","chat":"` + chat + `",` + extra + `"checklist":{"title":"<b>t</b>",` + titleMode +
				`"tasks":[{"id":1,` + taskMode + `"text":"a"}]}}`
		}
		_, err, record := runSend(t, tool, args(`"parse_mode":"HTML",`, `"parse_mode":"MarkdownV2",`), sentAnswer,
			"business/b1")
		if err != nil || len(record.calls) != 1 {
			t.Fatalf("%s: err %v, calls %v", tool, err, record.calls)
		}
		for _, want := range []string{`"parse_mode":"HTML"`, `"text":"a","parse_mode":"MarkdownV2"`} {
			if !strings.Contains(record.calls[0].body, want) {
				t.Errorf("%s: body %s lacks %s", tool, record.calls[0].body, want)
			}
		}
		_, _, record = runSend(t, tool, args("", ""), sentAnswer, "business/b1")
		if len(record.calls) != 1 || strings.Contains(record.calls[0].body, "parse_mode") {
			t.Errorf("%s without parse_mode: %v", tool, record.calls)
		}
		for _, bad := range [][2]string{{`"parse_mode":"Markdown",`, ""}, {"", `"parse_mode":"Markdown",`}} {
			_, err, record = runSend(t, tool, args(bad[0], bad[1]), sentAnswer, "business/b1")
			var refused *provider.InvalidRequestError
			if !errors.As(err, &refused) || record.lookups != 0 || len(record.calls) != 0 {
				t.Errorf("%s %v: err %v, lookups %d, calls %v", tool, bad, err, record.lookups, record.calls)
			}
		}
	}
}

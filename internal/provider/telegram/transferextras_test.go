package telegram

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

func TestTransferDetailsReachTheRequest(t *testing.T) {
	for name, c := range map[string]struct{ tool, args, want string }{
		"forward": {"messages.forward", `{"message_id":1,"video_start_timestamp":0}`, `"video_start_timestamp":0`},
		"copy": {"messages.copy", `{"message_id":1,"video_start_timestamp":5,"caption":"c","show_caption_above_media":true}`,
			`"video_start_timestamp":5,"show_caption_above_media":true`},
		"copy several": {"messages.copy", `{"message_ids":[1,2],"remove_caption":true}`, `"remove_caption":true`},
	} {
		answer := sentAnswer
		if name == "copy several" {
			answer = `[{"message_id":7}]`
		}
		_, err, record := runSend(t, c.tool, c.args, answer, "-1001")
		if err != nil || len(record.calls) != 1 || !strings.Contains(record.calls[0].body, c.want) {
			t.Errorf("%s: %v %v", name, err, record.calls)
		}
	}
}

func TestTransferDetailsRefusedBeforeSecretAndIO(t *testing.T) {
	for name, c := range map[string]struct{ tool, args string }{
		"start of several":       {"messages.forward", `{"message_ids":[1,2],"video_start_timestamp":1}`},
		"negative start":         {"messages.copy", `{"message_id":1,"video_start_timestamp":-1}`},
		"above without caption":  {"messages.copy", `{"message_id":1,"show_caption_above_media":true}`},
		"remove from one":        {"messages.copy", `{"message_id":1,"remove_caption":true}`},
		"remove when forwarding": {"messages.forward", `{"message_ids":[1,2],"remove_caption":true}`},
	} {
		_, err, record := runSend(t, c.tool, c.args, sentAnswer, "-1001")
		var refused *provider.InvalidRequestError
		if !(errors.As(err, &refused) || name == "remove when forwarding" && err != nil) || record.lookups != 0 || len(record.calls) != 0 {
			t.Errorf("%s: %v, %d lookups, %d calls", name, err, record.lookups, len(record.calls))
		}
	}
}

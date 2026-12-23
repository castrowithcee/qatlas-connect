package telegram

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

func TestPollExtrasReachTheRequest(t *testing.T) {
	const args = `{"question":"q","options":["a"],"is_anonymous":false,"description":"d","allows_revoting":false,` +
		`"shuffle_options":true,"allow_adding_options":true,"hide_results_until_closes":true,"members_only":true,` +
		`"country_codes":["DE","FT"],"is_closed":true}`
	_, err, record := runSend(t, "polls.send", args, sentAnswer, "-1001")
	const want = `{"chat_id":"-1001","question":"q","options":[{"text":"a"}],"is_anonymous":false,"description":"d",` +
		`"allows_revoting":false,"shuffle_options":true,"allow_adding_options":true,"hide_results_until_closes":true,` +
		`"members_only":true,"country_codes":["DE","FT"],"is_closed":true}`
	if err != nil || len(record.calls) != 1 || record.calls[0].body != want {
		t.Fatalf("err %v, calls %v, want %s", err, record.calls, want)
	}
	_, err, record = runSend(t, "polls.send", `{"question":"q","options":["a"]}`, sentAnswer, "-1001")
	if err != nil || record.calls[0].body != `{"chat_id":"-1001","question":"q","options":[{"text":"a"}]}` {
		t.Fatalf("plain: err %v, calls %v", err, record.calls)
	}
}

func TestPollExtrasRefusedBeforeSecretAndNetwork(t *testing.T) {
	for name, c := range map[string]struct{ extra, target string }{
		"long description":   {`"description":"` + strings.Repeat("x", 1025) + `"`, "-1001"},
		"adding anonymous":   {`"allow_adding_options":true`, "-1001"},
		"adding in quiz":     {`"allow_adding_options":true,"is_anonymous":false,"type":"quiz","correct_option_ids":[0]`, "-1001"},
		"lower case country": {`"country_codes":["de"]`, "-1001"},
		"members in private": {`"members_only":true`, "42"},
		"country in topic":   {`"country_codes":["DE"],"message_thread_id":3`, "-1001"},
	} {
		_, err, record := runSend(t, "polls.send", `{"question":"q","options":["a"],`+c.extra+`}`, sentAnswer, c.target)
		var refused *provider.InvalidRequestError
		if !errors.As(err, &refused) || record.lookups != 0 || len(record.calls) != 0 {
			t.Errorf("%s: err %v, %d lookups, %d calls", name, err, record.lookups, len(record.calls))
		}
	}
}

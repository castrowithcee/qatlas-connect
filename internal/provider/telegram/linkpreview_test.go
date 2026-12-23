package telegram

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

func TestMessageLinkPreviewReachesTheRequest(t *testing.T) {
	const args = `{"text":"t","link_preview_options":{"url":"http://example.test/a","prefer_large_media":true,` +
		`"show_above_text":true}}`
	_, err, record := runSend(t, "messages.send", args, sentAnswer, "-1001")
	const want = `"link_preview_options":{"url":"http://example.test/a","prefer_large_media":true,"show_above_text":true}`
	if err != nil || len(record.calls) != 1 || !strings.Contains(record.calls[0].body, want) {
		t.Fatalf("err %v, calls %v, want %s", err, record.calls, want)
	}
	for args, want := range map[string]string{
		`{"text":"t"}`:                           `{"chat_id":"-1001","text":"t"}`,
		`{"text":"t","link_preview_options":{}}`: `{"chat_id":"-1001","text":"t"}`,
		`{"text":"t","disable_link_preview":true}`: `{"chat_id":"-1001","text":"t",` +
			`"link_preview_options":{"is_disabled":true}}`,
	} {
		_, err, record = runSend(t, "messages.send", args, sentAnswer, "-1001")
		if err != nil || len(record.calls) != 1 || record.calls[0].body != want {
			t.Errorf("%s: err %v, calls %v, want %s", args, err, record.calls, want)
		}
	}
}

func TestMessageLinkPreviewRefusedBeforeSecretAndNetwork(t *testing.T) {
	for _, extra := range []string{
		`"link_preview_options":{"url":"tg://resolve?domain=a"}`,
		`"link_preview_options":{"url":"ftp://example.test"}`,
		`"link_preview_options":{"url":"https://u:p@example.test"}`,
		`"link_preview_options":{"url":"https://example.test","prefer_small_media":true,"prefer_large_media":true}`,
		`"link_preview_options":{"prefer_small_media":true}`,
		`"link_preview_options":{"show_above_text":true},"disable_link_preview":true`,
	} {
		_, err, record := runSend(t, "messages.send", `{"text":"t",`+extra+`}`, sentAnswer, "-1001")
		var refused *provider.InvalidRequestError
		if !errors.As(err, &refused) || record.lookups != 0 || len(record.calls) != 0 {
			t.Errorf("%s: err %v, %d lookups, %d calls", extra, err, record.lookups, len(record.calls))
		}
	}
}

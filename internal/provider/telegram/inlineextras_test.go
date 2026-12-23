package telegram

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

func TestInlineAnswerSendsPreviewAndButton(t *testing.T) {
	env := newInlineEnv(t, botTarget)
	result := article("1")
	result["link_preview_options"] = map[string]any{"url": "https://example.test", "show_above_text": true}
	off := article("2")
	off["disable_link_preview"] = true
	_, err := env.inline(t, map[string]any{"inline_ref": signRef(testToken, refInlineQuery, botTarget, "Q1"),
		"results": []any{result, off}, "button": map[string]any{"text": "Connect", "start_parameter": "link_1"}})
	if err != nil || len(env.calls) != 1 {
		t.Fatalf("err %v, calls %v", err, env.calls)
	}
	for _, want := range []string{
		`"link_preview_options":{"url":"https://example.test","show_above_text":true}`,
		`"link_preview_options":{"is_disabled":true}`,
		`"button":{"text":"Connect","start_parameter":"link_1"}`,
	} {
		if !strings.Contains(env.calls[0], want) {
			t.Errorf("body %s lacks %s", env.calls[0], want)
		}
	}
}

func TestInlineAnswerRefusesPreviewAndButtonBeforeSecretAndNetwork(t *testing.T) {
	preview := article("1")
	preview["link_preview_options"] = map[string]any{"prefer_large_media": true}
	for name, extra := range map[string]map[string]any{
		"preview":           {"results": []any{preview}},
		"button text":       {"button": map[string]any{"text": "", "start_parameter": "a"}},
		"button parameter":  {"button": map[string]any{"text": "a", "start_parameter": "a b"}},
		"missing parameter": {"button": map[string]any{"text": "a"}},
	} {
		env := newInlineEnv(t, botTarget)
		args := map[string]any{"inline_ref": signRef(testToken, refInlineQuery, botTarget, "Q1"),
			"results": []any{article("1")}}
		for key, value := range extra {
			args[key] = value
		}
		_, err := env.inline(t, args)
		var refused *provider.InvalidRequestError
		if !errors.As(err, &refused) || *env.lookups != 0 || len(env.calls) != 0 {
			t.Errorf("%s: err %v, lookups %d, calls %v", name, err, *env.lookups, env.calls)
		}
	}
}

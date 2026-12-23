package matomo

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

const clientArguments = `"cookiesSupported":true,"clientHints":{"platform":"Linux","mobile":false,` +
	`"fullVersionList":[{"brand":"Example","version":"1.0"}]}`

// withClient adds the client arguments to an argument object or batch entry.
func withClient(object, extra string) string {
	return strings.TrimSuffix(object, "}") + "," + extra + "}"
}

func assertClient(t *testing.T, name string, form url.Values) {
	t.Helper()
	var hints map[string]any
	if form.Get("cookie") != "1" || json.Unmarshal([]byte(form.Get("uadata")), &hints) != nil ||
		hints["platform"] != "Linux" || hints["mobile"] != false || hints["fullVersionList"] == nil {
		t.Errorf("%s: cookie = %q, uadata = %q", name, form.Get("cookie"), form.Get("uadata"))
	}
}

func TestTrackingClientArgumentsAreSentByEveryTool(t *testing.T) {
	for _, tool := range trackingTools {
		var calls []call
		env := newTrackingEnvironment(t, &calls, noContent)
		for _, arguments := range []string{tool.arguments, withClient(tool.arguments, clientArguments),
			withClient(tool.arguments, `"cookiesSupported":false`)} {
			if _, err := env.change(tool.id, "trk", arguments); err != nil {
				t.Fatalf("%s: %v", tool.id, err)
			}
		}
		for _, c := range calls {
			c.form.Del("rand")
		}
		assertClient(t, tool.id, calls[1].form)
		calls[1].form.Del("cookie")
		calls[1].form.Del("uadata")
		plain := calls[0].form.Encode()
		if calls[0].form.Has("cookie") || calls[0].form.Has("uadata") || calls[1].form.Encode() != plain ||
			calls[2].form.Encode() != plain {
			t.Errorf("%s: plain %q, other %q and %q", tool.id, plain, calls[1].form.Encode(), calls[2].form.Encode())
		}
	}
}

func TestTrackingClientArgumentsAreSentByBatchEntries(t *testing.T) {
	var calls []call
	env := newTrackingEnvironment(t, &calls, batchAnswering(200, batchAnswerOf(len(batchEntries), 0)))
	entries := make([]string, 0, len(batchEntries))
	for _, e := range batchEntries {
		entries = append(entries, withClient(e.entry, clientArguments))
	}
	if _, err := env.change(batchTool, "trk", batchArguments(`"idSite":1,`, entries...)); err != nil {
		t.Fatal(err)
	}
	var body struct {
		Requests []string `json:"requests"`
	}
	if len(calls) != 1 || json.Unmarshal([]byte(calls[0].body), &body) != nil || len(body.Requests) != len(entries) {
		t.Fatalf("calls = %+v", calls)
	}
	for _, request := range body.Requests {
		form, err := url.ParseQuery(strings.TrimPrefix(request, "?"))
		if err != nil {
			t.Fatal(err)
		}
		assertClient(t, request, form)
	}
}

func TestTrackingClientArgumentsAreRefusedBeforeSecretAndNetwork(t *testing.T) {
	var calls []call
	env := newTrackingEnvironment(t, &calls, noContent)
	for name, extra := range map[string]string{
		"cookie as number": `"cookiesSupported":1`,
		"hints as text":    `"clientHints":"{}"`,
		"hints as list":    `"clientHints":[1]`,
		"empty hints":      `"clientHints":{}`,
		"oversized hints":  `"clientHints":{"model":"` + strings.Repeat("x", maxClientHints) + `"}`,
	} {
		// The override makes the call need the token, so a late check would read it.
		extra += `,"clientIp":"192.0.2.7"`
		single := withClient(trackingTools[0].arguments, extra)
		if _, err := env.change(trackingTools[0].id, "trk", single); !isInvalidRequest(err) {
			t.Errorf("%s: err = %v", name, err)
		}
		batch := batchArguments(`"idSite":1,`, withClient(batchEntries[0].entry, extra))
		if _, err := env.change(batchTool, "trk", batch); !isInvalidRequest(err) {
			t.Errorf("batch %s: err = %v", name, err)
		}
	}
	if len(calls) != 0 || *env.reads != 0 {
		t.Errorf("calls = %d, reads = %d", len(calls), *env.reads)
	}
}

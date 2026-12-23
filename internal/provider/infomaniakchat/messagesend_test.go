package infomaniakchat

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// sendBody sends one message against a fake instance and returns the body of the POST.
func sendBody(t *testing.T, arguments string) string {
	t.Helper()
	var calls []call
	env := newEnvironment(t, &calls, func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/v4/channels/"+chanA {
			return jsonResponse(200, channelJSONOf(chanA, teamA, "Channel A")), nil
		}
		if r.Method == http.MethodPost && r.URL.Path == "/api/v4/posts" {
			return jsonResponse(201, postJSONOf("sent1", chanA, "", "user1", messageCanary, 1735689600000)), nil
		}
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		return nil, nil
	})
	if _, err := env.confirmed(messagesSend.ID, "channel", arguments); err != nil {
		t.Fatalf("invoke() = %v", err)
	}
	if countMethod(calls, http.MethodPost) != 1 {
		t.Fatalf("calls = %+v, want exactly one POST", calls)
	}
	return calls[len(calls)-1].body
}

func TestMessagesSendSendsPriorityAcknowledgementAndProps(t *testing.T) {
	base := `{"channel_id":"` + chanA + `","text":"hi"`
	for extra, want := range map[string]string{
		``:                                  `{"channel_id":"` + chanA + `","message":"hi"}`,
		`,"priority":""`:                    `{"channel_id":"` + chanA + `","message":"hi"}`,
		`,"requested_ack":false,"props":{}`: `{"channel_id":"` + chanA + `","message":"hi"}`,
		`,"priority":"urgent"`: `{"channel_id":"` + chanA + `","message":"hi",` +
			`"metadata":{"priority":{"priority":"urgent"}}}`,
		`,"requested_ack":true`: `{"channel_id":"` + chanA + `","message":"hi",` +
			`"metadata":{"priority":{"priority":"","requested_ack":true}}}`,
		`,"props":{"attachments":[{"text":"a"}],"n":12345678901234567}`: `{"channel_id":"` + chanA + `","message":"hi",` +
			`"props":{"attachments":[{"text":"a"}],"n":12345678901234567}}`,
	} {
		if got := sendBody(t, base+extra+`}`); got != want {
			t.Fatalf("%s: body = %s, want %s", extra, got, want)
		}
	}
}

func TestMessagesSendRefusesInvalidExtrasBeforeSecretAndNetwork(t *testing.T) {
	var calls []call
	env := newEnvironment(t, &calls, func(r *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		return nil, nil
	})
	deep := strings.Repeat(`{"a":`, freeObjectDepth+1) + `1` + strings.Repeat(`}`, freeObjectDepth+1)
	big, _ := json.Marshal(map[string]any{"a": slices.Repeat([]string{strings.Repeat("x", 1000)}, 20)})
	refused := []string{
		`"priority":"high"`,
		`"priority":"urgent","root_id":"` + rootInChanA + `"`,
		`"requested_ack":true,"root_id":"` + rootInChanA + `"`,
		`"props":[]`,
		`"props":` + deep,
		`"props":` + string(big),
		`"props":{"a":"` + strings.Repeat("x", freeObjectText+1) + `"}`,
		`"props":{"attachments":"[]"}`,
		`"props":{"attachments":[{"Actions":[{"name":"go"}]}]}`,
		`"props":{"x":{"integration":{"url":"https://example.com"}}}`,
	}
	for _, key := range reservedProps {
		refused = append(refused, `"props":{"`+strings.ToUpper(key)+`":"true"}`)
	}
	for _, extra := range refused {
		_, err := env.confirmed(messagesSend.ID, "channel", `{"channel_id":"`+chanA+`","text":"hi",`+extra+`}`)
		if !isInvalidRequest(err) || len(calls) != 0 || *env.reads != 0 {
			t.Fatalf("%.80s: err = %v, calls = %d, reads = %d", extra, err, len(calls), *env.reads)
		}
	}
}

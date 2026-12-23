package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	sentAnswer = `{"message_id":7,"date":1700000000,"document":{"file_id":"DOC"},"poll":{"id":"1"}}`
)

type sendRecord struct {
	lookups int
	calls   []recorded
}

// runSend invokes a registered tool on a connection with the given targets against a fake Bot API.
func runSend(t *testing.T, tool, args, answer string, targets ...string) (string, error, sendRecord) {
	t.Helper()
	reg := capability.NewRegistry()
	if err := Register(reg); err != nil {
		t.Fatal(err)
	}
	_, handler, ok := reg.Lookup("telegram." + tool)
	if !ok {
		t.Fatalf("%s is not registered", tool)
	}
	record := sendRecord{}
	previous := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		data, _ := io.ReadAll(r.Body)
		name := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		record.calls = append(record.calls, recorded{name, string(data)})
		switch name {
		case "getChatMember":
			return response(200, `{"ok":true,"result":`+memberAnswer+`}`), nil
		case "sendMediaGroup":
			return response(200, `{"ok":true,"result":[`+answer+`,`+answer+`]}`), nil
		case "forwardMessages":
			return response(200, `{"ok":true,"result":[`+answer+`]}`), nil
		}
		return response(200, `{"ok":true,"result":`+answer+`}`), nil
	})
	t.Cleanup(func() { http.DefaultTransport = previous })
	red := &redact.Redactor{}
	secrets := secret.NewWith(func(string) string { record.lookups++; return testToken }, nil, nil, red)
	value, err := handler(withFiles(context.Background()), resolvedWith(targets...), secrets, red, json.RawMessage(args))
	encoded, _ := json.Marshal(value)
	return string(encoded), err, record
}

func TestSendOptionsReachTheRequest(t *testing.T) {
	document := `"file_ref":"` + signRef(testToken, refFile, "-1001", "DOC") + `"`
	reply := `"reply_to_message_id":5,"quote":"hi","quote_position":0,"quote_entities":[{"type":"bold","offset":0,` +
		`"length":2}],"allow_sending_without_reply":true`
	wireReply := `"reply_parameters":{"message_id":5,"allow_sending_without_reply":true,"quote":"hi",` +
		`"quote_entities":[{"type":"bold","offset":0,"length":2}],"quote_position":0}`
	keys := `"inline_keyboard":[[{"text":"a","callback_data":"x"}]]`
	markup := `"reply_markup":{"inline_keyboard":[[{"text":"a","callback_data":"x"}]]}`
	post := `"suggested_post_parameters":{"price":{"currency":"XTR","amount":5}}`
	topic := `"direct_messages_topic_id":3`
	all := topic + `,` + post + `,` + reply + `,` + keys
	wired := []string{topic, post, wireReply, markup}
	for tool, c := range map[string]struct {
		args string
		want []string
	}{
		"messages.send":      {`{"text":"t",` + topic + `,` + post + `,` + reply + `}`, []string{topic, post, wireReply}},
		"documents.send":     {`{` + document + `,` + all + `}`, wired},
		"stickers.send":      {`{` + document + `,` + all + `}`, wired},
		"locations.send":     {`{"latitude":1,"longitude":2,` + topic + `,` + post + `,` + reply + `}`, []string{topic, post, wireReply}},
		"dice.send":          {`{` + topic + `,` + post + `}`, []string{topic, post}},
		"rich-messages.send": {`{"blocks":[{"type":"paragraph","text":"x"}],` + topic + `,` + reply + `}`, []string{topic, wireReply}},
		"media-groups.send":  {`{"type":"document","items":[{` + document + `},{` + document + `}],` + topic + `,` + reply + `}`, []string{topic, wireReply}},
		"polls.send":         {`{"question":"q","options":["a"],` + reply + `,` + keys + `}`, []string{wireReply, markup}},
		"messages.forward":   {`{"message_id":1,` + topic + `,` + post + `}`, []string{topic, post}},
		"messages.copy":      {`{"message_id":1,` + all + `,"checklist_task_id":4}`, []string{topic, post, `"checklist_task_id":4`, markup}},
	} {
		_, err, record := runSend(t, tool, c.args, sentAnswer, "-1001")
		if err != nil || len(record.calls) != 1 {
			t.Errorf("%s: %v, %d calls", tool, err, len(record.calls))
			continue
		}
		for _, want := range c.want {
			if !strings.Contains(record.calls[0].body, want) {
				t.Errorf("%s: body %s lacks %s", tool, record.calls[0].body, want)
			}
		}
	}
}

func TestSendOptionsForPrivateChatsBusinessAndChecklists(t *testing.T) {
	effect := `"message_effect_id":"99"`
	for tool, args := range map[string]string{
		"messages.send": `{"text":"t",` + effect + `}`,
		"contacts.send": `{"phone_number":"1","first_name":"A",` + effect + `}`,
		"checklists.send": `{"business":"b1","chat":"` + businessRef("business/b1", "777") + `","checklist":` +
			`{"title":"t","tasks":[{"id":1,"text":"a"}]},"reply_to_message_id":5,"checklist_task_id":1,` + effect + `}`,
	} {
		_, err, record := runSend(t, tool, args, sentAnswer, "42", "business/b1")
		if err != nil || len(record.calls) != 1 || !strings.Contains(record.calls[0].body, effect) {
			t.Errorf("%s: %v %v", tool, err, record.calls)
		}
	}
}

func TestSendOptionsInAMultipartRequest(t *testing.T) {
	e := newMediaEnv(t)
	when := time.Now().Add(time.Hour).Unix()
	_, err := e.run(t, kindPhoto, map[string]any{"local_path": e.write(t, "a.jpg", 3), "direct_messages_topic_id": 3,
		"suggested_post_parameters": map[string]any{"send_date": when}, "reply_to_message_id": 5, "quote": "q",
		"inline_keyboard": [][]map[string]any{{{"text": "a", "callback_data": "x"}}}})
	if err != nil || len(e.requests) != 1 {
		t.Fatalf("%v, %d requests", err, len(e.requests))
	}
	body := string(e.requests[0].body)
	for _, want := range []string{"name=\"direct_messages_topic_id\"\r\n\r\n3\r\n", `{"message_id":5,"quote":"q"}`,
		"name=\"suggested_post_parameters\"\r\n\r\n{\"send_date\":", `{"inline_keyboard":[[{"text":"a","callback_data":"x"}]]}`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
}

func TestEphemeralSend(t *testing.T) {
	ephemeral := `{"message_id":0,"ephemeral_message_id":12,"date":1700000000}`
	callback := signRef(testToken, refCallback, "-1001", "press-1")
	args := `{"text":"t","ephemeral_message_parameters":{"receiver_user_id":7,"callback_ref":"` + callback + `"}}`
	out, err, record := runSend(t, "messages.send", args, ephemeral, "-1001")
	if err != nil || len(record.calls) != 2 || record.calls[0].method != "getChatMember" ||
		!strings.Contains(record.calls[1].body, `"ephemeral_message_parameters":{"receiver_user_id":7,"callback_query_id":"press-1"}`) {
		t.Fatalf("%v %v", err, record.calls)
	}
	if out != `{"date":1700000000,"ephemeral_message_id":12,"message_id":0}` {
		t.Errorf("out = %s", out)
	}
	// A user who is not the member the chat confirms gets nothing.
	_, err, record = runSend(t, "messages.send", `{"text":"t","ephemeral_message_parameters":{"receiver_user_id":8}}`,
		ephemeral, "-1001")
	if err == nil || len(record.calls) != 1 {
		t.Errorf("non-member: %v %v", err, record.calls)
	}
}

func TestSendOptionsRefusedBeforeSecretAndNetwork(t *testing.T) {
	text := func(extra string) string { return `{"text":"t",` + extra + `}` }
	past := `{"send_date":1}`
	cases := map[string][3]string{
		"quote without reply":      {"messages.send", text(`"quote":"q"`), "-1001"},
		"allow without reply":      {"messages.send", text(`"allow_sending_without_reply":true`), "-1001"},
		"position without quote":   {"messages.send", text(`"reply_to_message_id":1,"quote_position":0`), "-1001"},
		"mode and entities":        {"messages.send", text(`"reply_to_message_id":1,"quote":"q","quote_parse_mode":"HTML","quote_entities":[{"type":"bold","offset":0,"length":1}]`), "-1001"},
		"link entity":              {"messages.send", text(`"reply_to_message_id":1,"quote":"q","quote_entities":[{"type":"text_mention","offset":0,"length":1}]`), "-1001"},
		"reply chat":               {"messages.send", text(`"reply_parameters":{"chat_id":5}`), "-1001"},
		"effect in group":          {"messages.send", text(`"message_effect_id":"1"`), "-1001"},
		"topic in private chat":    {"messages.send", text(`"direct_messages_topic_id":1`), "42"},
		"topic and thread":         {"messages.send", text(`"direct_messages_topic_id":1,"message_thread_id":2`), "-1001"},
		"post in private chat":     {"messages.send", text(`"suggested_post_parameters":{}`), "42"},
		"post date past":           {"messages.send", text(`"suggested_post_parameters":` + past), "-1001"},
		"post price":               {"messages.send", text(`"suggested_post_parameters":{"price":{"currency":"XTR","amount":4}}`), "-1001"},
		"ephemeral empty":          {"messages.send", text(`"ephemeral_message_parameters":{}`), "-1001"},
		"ephemeral quote":          {"messages.send", text(`"reply_to_message_id":1,"quote":"q","ephemeral_message_parameters":{"receiver_user_id":7}`), "-1001"},
		"foreign callback":         {"messages.send", text(`"ephemeral_message_parameters":{"callback_ref":"` + signRef(testToken, refCallback, "-1002", "p") + `"}`), "-1001"},
		"keyboard on copied batch": {"messages.copy", `{"message_ids":[1,2],"inline_keyboard":[[{"text":"a","callback_data":"x"}]]}`, "-1001"},
		"effect on batch":          {"messages.forward", `{"message_ids":[1,2],"message_effect_id":"1"}`, "42"},
		"reply in topic only chat": {"messages.copy", `{"message_id":1,"reply_to_message_id":2}`, "-1001/topics/3"},
		"business topic":           {"messages.send", `{"text":"t","business":"b1","chat":"` + businessRef("business/b1", "777") + `","direct_messages_topic_id":1}`, "business/b1"},
	}
	for name, c := range cases {
		_, err, record := runSend(t, c[0], c[1], sentAnswer, c[2])
		var refused *provider.InvalidRequestError
		var failed *provider.Error
		// These run into the checks every tool shares.
		shared := name == "reply chat" || name == "foreign callback" || name == "reply in topic only chat"
		if !(errors.As(err, &refused) || shared && errors.As(err, &failed)) || record.lookups != 0 || len(record.calls) != 0 {
			t.Errorf("%s: err %v, lookups %d, calls %v", name, err, record.lookups, record.calls)
		}
	}
}

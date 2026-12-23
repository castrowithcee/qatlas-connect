package todoist

import (
	"fmt"
	"testing"
)

func TestCommentCreateNotifies(t *testing.T) {
	env := newEnvironment(t, &fakeTodoist{})
	for _, tt := range []struct{ arguments, body string }{
		{`{"task_id":"taskDue","content":"x"}`, `map[content:x task_id:taskDue]`},
		{`{"task_id":"taskDue","content":"x","uids_to_notify":["12","34"]}`, `map[content:x task_id:taskDue uids_to_notify:[12 34]]`},
	} {
		before := len(env.fake.recorded())
		if _, err := env.change("todoist.comments.create", "writer", tt.arguments); err != nil {
			t.Fatalf("%s = %v", tt.arguments, err)
		}
		sent := writes(env.fake.recorded()[before:])
		if len(sent) != 1 || fmt.Sprint(bodyOf(t, sent[0])) != tt.body {
			t.Errorf("%s sent %+v, want body %s", tt.arguments, sent, tt.body)
		}
	}
	before, reads := len(env.fake.recorded()), *env.reads
	for _, arguments := range []string{
		`{"task_id":"taskDue","content":"x","uids_to_notify":["abc"]}`,
		`{"task_id":"taskDue","content":"x","uids_to_notify":[12]}`,
	} {
		_, err := env.change("todoist.comments.create", "writer", arguments)
		if err == nil || len(env.fake.recorded()) != before || *env.reads != reads {
			t.Errorf("%s = %v, want refusal before any IO", arguments, err)
		}
	}
}

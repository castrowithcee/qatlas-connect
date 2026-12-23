package todoist

import (
	"fmt"
	"testing"
)

func TestTaskCreateDeadlineAndOrder(t *testing.T) {
	env := newEnvironment(t, &fakeTodoist{})
	for _, tt := range []struct{ arguments, body string }{
		{`{"content":"x"}`, `map[content:x]`},
		{`{"content":"x","deadline_date":"2026-10-05","order":0}`, `map[content:x deadline_date:2026-10-05 order:0]`},
	} {
		before := len(env.fake.recorded())
		if _, err := env.change("todoist.tasks.create", "accountwriter", tt.arguments); err != nil {
			t.Fatalf("%s = %v", tt.arguments, err)
		}
		sent := writes(env.fake.recorded()[before:])
		if len(sent) != 1 || fmt.Sprint(bodyOf(t, sent[0])) != tt.body {
			t.Errorf("%s sent %+v, want body %s", tt.arguments, sent, tt.body)
		}
	}
	before, reads := len(env.fake.recorded()), *env.reads
	for _, arguments := range []string{
		`{"content":"x","deadline_date":"2026-13-01"}`,
		`{"content":"x","order":2147483648}`,
		`{"content":"x","order":1.5}`,
	} {
		_, err := env.change("todoist.tasks.create", "accountwriter", arguments)
		if err == nil || len(env.fake.recorded()) != before || *env.reads != reads {
			t.Errorf("%s = %v, want refusal before any IO", arguments, err)
		}
	}
}

package todoist

import (
	"fmt"
	"testing"
)

func TestProjectCreateIconAndOrderKey(t *testing.T) {
	env := newEnvironment(t, &fakeTodoist{})
	for _, tt := range []struct{ arguments, body string }{
		{`{"name":"Garden"}`, `map[name:Garden]`},
		{`{"name":"Garden","icon":"lightbulb","order_key":"a0"}`, `map[icon:lightbulb name:Garden order_key:a0]`},
	} {
		before := len(env.fake.recorded())
		if _, err := env.change("todoist.projects.create", "organizer", tt.arguments); err != nil {
			t.Fatalf("%s = %v", tt.arguments, err)
		}
		sent := writes(env.fake.recorded()[before:])
		if len(sent) != 1 || fmt.Sprint(bodyOf(t, sent[0])) != tt.body {
			t.Errorf("%s sent %+v, want body %s", tt.arguments, sent, tt.body)
		}
	}
	before, reads := len(env.fake.recorded()), *env.reads
	for _, arguments := range []string{
		`{"name":"x","icon":"rocket"}`,
		`{"name":"x","order_key":" a"}`,
		`{"name":"x","order_key":""}`,
	} {
		_, err := env.change("todoist.projects.create", "organizer", arguments)
		if err == nil || len(env.fake.recorded()) != before || *env.reads != reads {
			t.Errorf("%s = %v, want refusal before any IO", arguments, err)
		}
	}
}

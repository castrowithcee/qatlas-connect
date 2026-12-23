package todoist

import (
	"fmt"
	"testing"
)

func TestReminderCreateRecipientAndTimezone(t *testing.T) {
	env := newEnvironment(t, &fakeTodoist{})
	for _, tt := range []struct{ arguments, body string }{
		{`{"task_id":"taskDue","minute_offset":30}`, `map[minute_offset:30 reminder_type:relative task_id:taskDue]`},
		{`{"task_id":"taskDue","due_datetime":"2026-09-30T09:00:00Z","timezone":"Europe/Madrid","notify_uid":"1234567"}`, `map[due:map[date:2026-09-30T09:00:00Z timezone:Europe/Madrid] notify_uid:1234567 reminder_type:absolute task_id:taskDue]`},
	} {
		before := len(env.fake.recorded())
		if _, err := env.change("todoist.reminders.create", "writer", tt.arguments); err != nil {
			t.Fatalf("%s = %v", tt.arguments, err)
		}
		sent := writes(env.fake.recorded()[before:])
		if len(sent) != 1 || fmt.Sprint(bodyOf(t, sent[0])) != tt.body {
			t.Errorf("%s sent %+v, want body %s", tt.arguments, sent, tt.body)
		}
	}
	before, reads := len(env.fake.recorded()), *env.reads
	for _, arguments := range []string{
		`{"task_id":"taskDue","minute_offset":30,"timezone":"Europe/Madrid"}`,
		`{"task_id":"taskDue","due_string":"tomorrow","timezone":" x"}`,
		`{"task_id":"taskDue","minute_offset":30,"notify_uid":"a/b"}`,
	} {
		_, err := env.change("todoist.reminders.create", "writer", arguments)
		if err == nil || len(env.fake.recorded()) != before || *env.reads != reads {
			t.Errorf("%s = %v, want refusal before any IO", arguments, err)
		}
	}
}

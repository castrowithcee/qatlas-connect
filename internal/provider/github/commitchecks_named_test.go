package github

import (
	"context"
	"testing"
	"time"
)

// The filters that name the check runs a commit wait expects.
var namedWaitArguments = map[string]string{
	"check_name": `{"ref":"main","check_name":"final-check"}`,
	"app_id":     `{"ref":"main","app_id":15368}`,
}

func TestCommitWaitNamedCheckWaitsUntilItAppears(t *testing.T) {
	for filter, arguments := range namedWaitArguments {
		for name, ctx := range map[string]context.Context{"broker": context.Background(), "command": cliWait(5 * time.Second)} {
			w := newCommitWaitFixture(t, func(poll int, p *fakePulls) int {
				switch {
				case poll == 3:
					p.runs = map[string][]fakeCheckRun{waitOldHead: {checkRun("final-check", "in_progress", "")}}
				case poll > 3:
					p.runs = map[string][]fakeCheckRun{waitOldHead: {checkRun("final-check", "completed", "success")}}
				}
				return 0
			})
			got, err := commitWait(w, ctx, arguments)
			if err != nil || got.Result != "pass" || got.Polls != 4 || len(got.Checks) != 1 {
				t.Errorf("%s %s: got %+v, %v, want pass after 4 polls and no none before", filter, name, got, err)
			}
		}
	}
}

func TestCommitWaitNamedCheckThatNeverAppearsEndsAtTheLimit(t *testing.T) {
	for filter, arguments := range namedWaitArguments {
		w := newCommitWaitFixture(t, func(int, *fakePulls) int { return 0 })
		got, err := commitWait(w, cliWait(60*time.Millisecond), arguments)
		if err != nil || got.Result != "timeout" || got.Polls <= checksWaitNonePolls {
			t.Errorf("%s command: got %+v, %v, want timeout after more than %d polls", filter, got, err, checksWaitNonePolls)
		}
		checksWaitSlice = 60 * time.Millisecond
		got, err = commitWait(w, context.Background(), arguments)
		if err != nil || got.Result != "pending" || got.Polls <= checksWaitNonePolls {
			t.Errorf("%s broker: got %+v, %v, want pending after more than %d polls", filter, got, err, checksWaitNonePolls)
		}
	}
}

func TestCommitWaitNamedCheckDoesNotPassOnAStatusAlone(t *testing.T) {
	w := newCommitWaitFixture(t, func(_ int, p *fakePulls) int {
		p.statuses = map[string][]fakeStatus{waitOldHead: {{context: "ci/legacy", state: "success"}}}
		return 0
	})
	got, err := commitWait(w, cliWait(60*time.Millisecond), namedWaitArguments["check_name"])
	if err != nil || got.Result != "timeout" || len(got.Checks) != 1 {
		t.Errorf("got %+v, %v, want timeout with the status read, not pass", got, err)
	}
}

func TestCommitWaitNamedCheckStillFailsOnAFailingStatus(t *testing.T) {
	w := newCommitWaitFixture(t, func(_ int, p *fakePulls) int {
		p.statuses = map[string][]fakeStatus{waitOldHead: {{context: "ci/legacy", state: "failure"}}}
		return 0
	})
	got, err := commitWait(w, cliWait(5*time.Second), namedWaitArguments["check_name"])
	if err != nil || got.Result != "fail" || got.Polls != 1 {
		t.Errorf("got %+v, %v, want fail at once", got, err)
	}
}

// Without a name or app filter nothing is expected, so an empty commit still ends as none.
func TestCommitWaitWithoutNamingFilterStillAnswersNone(t *testing.T) {
	w := newCommitWaitFixture(t, func(int, *fakePulls) int { return 0 })
	got, err := commitWait(w, context.Background(), `{"ref":"main","status":"completed"}`)
	if err != nil || got.Result != "none" || got.Polls != checksWaitNonePolls {
		t.Errorf("got %+v, %v, want none after %d polls", got, err, checksWaitNonePolls)
	}
}

func TestCheckExpectationMatchesARunOrAStatusContext(t *testing.T) {
	read := &commitChecks{Runs: []string{"build"}, Contexts: []string{"ci/legacy"}}
	for _, test := range []struct {
		expect checkExpectation
		want   bool
	}{
		{checkExpectation{}, true},
		{checkExpectation{anyRun: true}, true},
		{checkExpectation{names: []string{"build", "ci/legacy"}}, true},
		{checkExpectation{names: []string{"build", "final-check"}}, false},
	} {
		if got := test.expect.met(read); got != test.want {
			t.Errorf("%+v: met = %v, want %v", test.expect, got, test.want)
		}
	}
	if (checkExpectation{anyRun: true}).met(&commitChecks{Contexts: []string{"ci/legacy"}}) {
		t.Error("a status alone met the expectation of a check run")
	}
}

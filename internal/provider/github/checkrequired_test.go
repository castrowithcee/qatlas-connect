package github

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// rulesServer answers the branch and rules reads of a wait fixture; status other than zero fails the rules.
type rulesServer struct {
	rules    string
	status   int
	branches map[string]bool
	reads    atomic.Int32
	paths    []string
}

// requireChecks makes the branch main of w hold a ruleset that requires the contexts, and the pull request 7
// target it.
func requireChecks(w *waitFixture, contexts ...string) *rulesServer {
	entries := make([]string, len(contexts))
	for i, name := range contexts {
		entries[i] = fmt.Sprintf(`{"context":%q}`, name)
	}
	rules := `[{"type":"deletion"}]`
	if len(contexts) > 0 {
		rules = `[{"type":"deletion"},{"type":"required_status_checks","ruleset_source_type":"Repository",` +
			`"ruleset_id":1,"parameters":{"strict_required_status_checks_policy":false,"required_status_checks":[` +
			strings.Join(entries, ",") + `]}}]`
	}
	s := &rulesServer{rules: rules, branches: map[string]bool{"main": true}}
	w.p.pulls[0].baseBranch = "main"
	inner := w.f.failure
	w.f.failure = func(rw http.ResponseWriter, r *http.Request) bool {
		path := r.URL.EscapedPath()
		switch {
		case strings.Contains(path, "/rules/branches/"):
			s.reads.Add(1)
			s.paths = append(s.paths, path)
			rw.Header().Set("Content-Type", "application/json")
			if s.status != 0 {
				rw.WriteHeader(s.status)
				fmt.Fprint(rw, `{"message":"no"}`)
				return true
			}
			fmt.Fprint(rw, s.rules)
			return true
		case strings.Contains(path, "/branches/"):
			name := path[strings.LastIndex(path, "/branches/")+len("/branches/"):]
			if s.branches[name] {
				rw.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(rw, `{"name":%q}`, name)
			} else {
				rw.WriteHeader(http.StatusNotFound)
			}
			return true
		}
		return inner(rw, r)
	}
	return s
}

func newRequiredPullFixture(t *testing.T, onPoll func(int, *fakePulls) int, contexts ...string) (*waitFixture, *rulesServer) {
	w := newWaitFixture(t, onPoll)
	return w, requireChecks(w, contexts...)
}

func newRequiredCommitFixture(t *testing.T, onPoll func(int, *fakePulls) int, contexts ...string) (*waitFixture, *rulesServer) {
	w := newCommitWaitFixture(t, onPoll)
	return w, requireChecks(w, contexts...)
}

func onlyRuns(runs ...fakeCheckRun) func(int, *fakePulls) int {
	return func(_ int, p *fakePulls) int {
		p.runs = map[string][]fakeCheckRun{waitOldHead: runs}
		return 0
	}
}

func appearing(poll int, p *fakePulls) int {
	switch {
	case poll == 4:
		p.runs = map[string][]fakeCheckRun{waitOldHead: {checkRun("checks", "in_progress", "")}}
	case poll > 4:
		p.runs = map[string][]fakeCheckRun{waitOldHead: {checkRun("checks", "completed", "success")}}
	}
	return 0
}

// (a)
func TestPullWaitRequiredCheckThatAppearsLateEndsAsPass(t *testing.T) {
	for name, ctx := range map[string]context.Context{"broker": context.Background(), "command": cliWait(5 * time.Second)} {
		w, _ := newRequiredPullFixture(t, appearing, "checks")
		got, err := w.wait(ctx, `{"number":7}`)
		if err != nil || got.Result != "pass" || got.Polls != 5 {
			t.Errorf("%s: got %+v, %v, want pass after 5 polls and no none before", name, got, err)
		}
	}
}

// (b)
func TestPullWaitOtherCheckDoesNotSatisfyARequiredOne(t *testing.T) {
	w, _ := newRequiredPullFixture(t, onlyRuns(checkRun("lint", "completed", "success")), "checks")
	got, err := w.wait(cliWait(60*time.Millisecond), `{"number":7}`)
	if err != nil || got.Result != "timeout" || len(got.Checks) != 1 {
		t.Errorf("got %+v, %v, want timeout, not pass", got, err)
	}
}

func TestPullWaitOtherCheckStillFailsAtOnce(t *testing.T) {
	w, _ := newRequiredPullFixture(t, onlyRuns(checkRun("lint", "completed", "failure")), "checks")
	got, err := w.wait(cliWait(5*time.Second), `{"number":7}`)
	if err != nil || got.Result != "fail" || got.Polls != 1 {
		t.Errorf("got %+v, %v, want fail at once", got, err)
	}
}

// (c)
func TestPullWaitRequiredCheckThatNeverAppearsEndsAtTheLimit(t *testing.T) {
	w, _ := newRequiredPullFixture(t, func(int, *fakePulls) int { return 0 }, "checks")
	got, err := w.wait(cliWait(60*time.Millisecond), `{"number":7}`)
	if err != nil || got.Result != "timeout" || got.Polls <= checksWaitNonePolls {
		t.Errorf("command: got %+v, %v, want timeout after more than %d polls", got, err, checksWaitNonePolls)
	}
	checksWaitSlice = 60 * time.Millisecond
	got, err = w.wait(context.Background(), `{"number":7}`)
	if err != nil || got.Result != "pending" || got.Polls <= checksWaitNonePolls {
		t.Errorf("broker: got %+v, %v, want pending after more than %d polls", got, err, checksWaitNonePolls)
	}
}

// (d)
func TestPullWaitWithoutRequiredChecksAnswersNone(t *testing.T) {
	w, s := newRequiredPullFixture(t, func(int, *fakePulls) int { return 0 })
	got, err := w.wait(context.Background(), `{"number":7}`)
	if err != nil || got.Result != "none" || got.Polls != checksWaitNonePolls || s.reads.Load() != 1 {
		t.Errorf("got %+v, %v, %d rule reads, want none after %d polls", got, err, s.reads.Load(), checksWaitNonePolls)
	}
}

// (e)
func TestPullWaitUnreadableRulesBehaveAsWithoutRules(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusTooManyRequests, http.StatusInternalServerError} {
		w, s := newRequiredPullFixture(t, func(int, *fakePulls) int { return 0 }, "checks")
		s.status = status
		got, err := w.wait(context.Background(), `{"number":7}`)
		if err != nil || got.Result != "none" || got.Polls != checksWaitNonePolls {
			t.Errorf("status %d: got %+v, %v, want none after %d polls", status, got, err, checksWaitNonePolls)
		}
	}
}

func TestPullWaitEndedContextWhileReadingRulesIsAnAbort(t *testing.T) {
	w, s := newRequiredPullFixture(t, func(int, *fakePulls) int { return 0 }, "checks")
	ctx, cancel := context.WithCancel(cliWait(5 * time.Second))
	inner := w.f.failure
	w.f.failure = func(rw http.ResponseWriter, r *http.Request) bool {
		if strings.Contains(r.URL.Path, "/rules/branches/") {
			cancel()
		}
		return inner(rw, r)
	}
	if got, err := w.wait(ctx, `{"number":7}`); err == nil {
		t.Errorf("got %+v, want an error for the ended context (%d reads)", got, s.reads.Load())
	}
}

// (f)
func TestCommitWaitBranchRefFollowsTheRequiredChecks(t *testing.T) {
	w, _ := newRequiredCommitFixture(t, appearing, "checks")
	got, err := commitWait(w, cliWait(5*time.Second), `{"ref":"main"}`)
	if err != nil || got.Result != "pass" || got.Polls != 5 {
		t.Errorf("late: got %+v, %v, want pass after 5 polls", got, err)
	}
	w, _ = newRequiredCommitFixture(t, onlyRuns(checkRun("lint", "completed", "success")), "checks")
	if got, err = commitWait(w, cliWait(60*time.Millisecond), `{"ref":"main"}`); err != nil || got.Result != "timeout" {
		t.Errorf("other check: got %+v, %v, want timeout", got, err)
	}
	w, _ = newRequiredCommitFixture(t, func(int, *fakePulls) int { return 0 }, "checks")
	checksWaitSlice = 60 * time.Millisecond
	if got, err = commitWait(w, context.Background(), `{"ref":"main"}`); err != nil || got.Result != "pending" {
		t.Errorf("never: got %+v, %v, want pending", got, err)
	}
}

func TestCommitWaitShaAndTagRefsHaveNoTargetBranch(t *testing.T) {
	w, s := newRequiredCommitFixture(t, func(int, *fakePulls) int { return 0 }, "checks")
	w.p.refs[waitOldHead] = waitOldHead
	w.p.refs["v1"] = waitOldHead
	for _, ref := range []string{waitOldHead, "v1"} {
		got, err := commitWait(w, context.Background(), `{"ref":"`+ref+`"}`)
		if err != nil || got.Result != "none" || got.Polls != checksWaitNonePolls {
			t.Errorf("%s: got %+v, %v, want none after %d polls", ref, got, err, checksWaitNonePolls)
		}
	}
	if s.reads.Load() != 0 {
		t.Errorf("rules read %d times, want never", s.reads.Load())
	}
}

func TestCommitWaitNamedFilterIgnoresTheRules(t *testing.T) {
	for _, arguments := range namedWaitArguments {
		w, s := newRequiredCommitFixture(t, onlyRuns(checkRun("final-check", "completed", "success")), "checks")
		got, err := commitWait(w, cliWait(5*time.Second), arguments)
		if err != nil || got.Result != "pass" || s.reads.Load() != 0 {
			t.Errorf("%s: got %+v, %v, %d rule reads, want pass without reading the rules", arguments, got, err, s.reads.Load())
		}
	}
}

func TestCommitWaitUnreadableRulesBehaveAsWithoutRules(t *testing.T) {
	w, s := newRequiredCommitFixture(t, func(int, *fakePulls) int { return 0 }, "checks")
	s.status = http.StatusForbidden
	got, err := commitWait(w, context.Background(), `{"ref":"main"}`)
	if err != nil || got.Result != "none" {
		t.Errorf("got %+v, %v, want none", got, err)
	}
}

// (g)
func TestRequiredCheckIsMetByAStatusContext(t *testing.T) {
	w, _ := newRequiredPullFixture(t, func(_ int, p *fakePulls) int {
		p.statuses = map[string][]fakeStatus{waitOldHead: {{context: "ci/legacy", state: "success"}}}
		return 0
	}, "ci/legacy")
	got, err := w.wait(cliWait(5*time.Second), `{"number":7}`)
	if err != nil || got.Result != "pass" {
		t.Errorf("got %+v, %v, want pass", got, err)
	}
}

// (h) and the escaping of the branch name.
func TestRequiredChecksAreReadOncePerCallWithAnEscapedBranch(t *testing.T) {
	w, s := newRequiredPullFixture(t, appearing, "checks")
	w.p.pulls[0].baseBranch = "release/1.x"
	s.branches["release/1.x"] = true
	if got, err := w.wait(cliWait(5*time.Second), `{"number":7}`); err != nil || got.Result != "pass" || got.Polls != 5 {
		t.Fatalf("got %+v, %v, want pass after 5 polls", got, err)
	}
	if s.reads.Load() != 1 || !strings.HasSuffix(s.paths[0], "/rules/branches/release%2F1.x") {
		t.Errorf("rule reads %d %v, want one read of the escaped branch", s.reads.Load(), s.paths)
	}
	c, cs := newRequiredCommitFixture(t, appearing, "checks")
	if got, err := commitWait(c, cliWait(5*time.Second), `{"ref":"main"}`); err != nil || got.Result != "pass" || cs.reads.Load() != 1 {
		t.Errorf("commit wait: got %+v, %v, %d rule reads, want pass with one read", got, err, cs.reads.Load())
	}
}

func TestRequiredContextsListsEachOnce(t *testing.T) {
	rules := []BranchRule{{Type: "required_status_checks", Parameters: map[string]any{"required_status_checks": []any{
		map[string]any{"context": "a"}, map[string]any{"context": "b"}, map[string]any{"context": "a"}, map[string]any{"context": ""}, "x"}}},
		{Type: "required_status_checks", ParametersOmitted: true}, {Type: "deletion"}}
	if got := requiredContexts(rules); strings.Join(got, ",") != "a,b" {
		t.Errorf("got %v, want a,b", got)
	}
}

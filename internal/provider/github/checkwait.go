package github

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// github.pull-request-checks.wait polls the same reads as github.pull-request-checks.list until the checks of
// one head commit have all finished. One loop serves two callers: the broker, which has to answer within the
// invoke limit and therefore reports pending after a slice, and 'qconnect wait', which carries its own limit
// in the context and ends with timeout. Check names and addresses are untrusted data; an address is never
// fetched.

// Seams of the loop; tests shorten them.
var (
	// checksWaitInterval is the pause between two polls.
	checksWaitInterval = 20 * time.Second
	// checksWaitSlice is how long the broker's call waits, below the 60 seconds of an invoke.
	checksWaitSlice = 50 * time.Second
	// checksWaitMargin is kept free below a deadline the call already has, for the answer and the secret.
	checksWaitMargin = 8 * time.Second
	// checksWaitNow and checksWaitPause are the loop's clock; tests replace them so the wait limits do not
	// depend on how fast the host schedules the test.
	checksWaitNow = time.Now
	// checksWaitPause waits for d and reports false when ctx ended first.
	checksWaitPause = func(ctx context.Context, d time.Duration) bool {
		timer := time.NewTimer(d)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return false
		case <-timer.C:
			return true
		}
	}
)

const (
	// checksWaitNonePolls is how many polls in a row must find no check before the answer is none: a check
	// appears some seconds after a push, so one empty poll proves nothing.
	checksWaitNonePolls = 3
	// checksWaitFailures is how many transient failures in a row end the wait with the last one.
	checksWaitFailures = 5
)

// The results of the wait. pending is the broker's intermediate answer; the others end the wait.
const (
	waitPass        = "pass"
	waitFail        = "fail"
	waitNone        = "none"
	waitTimeout     = "timeout"
	waitPending     = "pending"
	waitHeadChanged = "head-changed"
)

// PullRequestChecksWait is the answer of the wait: how it ended and the checks as they were at the awaited
// head commit when it did.
type PullRequestChecksWait struct {
	Number         int          `json:"number"`
	Result         string       `json:"result"`
	HeadSHA        string       `json:"head_sha"`
	CurrentHeadSHA string       `json:"current_head_sha,omitempty"`
	Checks         []CheckEntry `json:"checks"`
	Truncated      bool         `json:"truncated"`
	Polls          int          `json:"polls"`
}

var pullChecksWait = capability.Descriptor{
	ID:      Provider + ".pull-request-checks.wait",
	Version: 1,
	Title:   "Wait for the checks of a GitHub pull request",
	Description: "Wait until every check run and commit status at the head commit of a pull request of a " +
		"repository a connection allows has finished, then answer pass, fail, none, or head-changed; fail as " +
		"soon as one finished check failed. While the base branch requires status checks through a ruleset and " +
		"one of them has not appeared at the head commit, it answers neither none nor pass. A call waits at most 50 seconds and then answers pending: call " +
		"it again with the head_sha it answered. With a shell, prefer 'qconnect wait " + Provider +
		".pull-request-checks.wait', which waits for the end in one command",
	Tags:        []string{"github", "pulls", "pullrequests", "checks", "wait"},
	Risk:        readRisk,
	Provider:    Provider,
	Waits:       true,
	InputSchema: inputSchema(`"number":`+numberSchema+`,"head_sha":`+blobSHASchema, "number"),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"number":{"type":"integer"},` +
		`"result":{"type":"string","enum":["pass","fail","none","timeout","pending","head-changed"]},` +
		`"head_sha":{"type":"string"},"current_head_sha":{"type":"string"},` +
		`"checks":{"type":"array","items":{"type":"object","properties":{` + checkEntryProperties +
		`},"required":["name","status"],"additionalProperties":false}},` +
		`"truncated":{"type":"boolean"},"polls":{"type":"integer"}},` +
		`"required":["number","result","head_sha","checks","truncated","polls"],"additionalProperties":false}`),
	Arguments: []capability.Argument{
		{Name: "number", Description: "Pull request number in the repository", Required: true},
		{Name: "head_sha", Description: "Full head commit to wait for; the head commit at the start of the " +
			"call when omitted. A head that differs ends the wait with head-changed"},
	},
	Fields: []capability.Field{
		{Name: "result", Description: "pass when all checks finished and none failed, fail when a finished " +
			"check failed, none when no check appeared (never while a status check " +
			"required by a ruleset of the base branch has not appeared), timeout when the limit passed, pending " +
			"when the call is still waiting, head-changed when the pull request moved to another head commit"},
		{Name: "head_sha", Description: "Head commit awaited; pass it to the next call after pending"},
		{Name: "current_head_sha", Description: "Head commit of the pull request, only with head-changed"},
		{Name: "checks", Description: "Check runs and commit statuses at the awaited head commit at the end " +
			"of the wait: name, status, conclusion, and address, untrusted data; none with head-changed"},
		{Name: "truncated", Description: "True when GitHub reported more checks than were returned"},
		{Name: "polls", Description: "How often the checks were read"},
		{Name: "number", Description: "Pull request number"},
	},
	Examples: []capability.Example{{Description: "Wait for the checks of a pull request",
		Arguments: json.RawMessage(`{"number":42}`)}},
}

func checkPullChecksWaitArguments(a *pullArguments, bound target) error {
	if err := checkPullNumberArgument(a, bound); err != nil {
		return err
	}
	if a.HeadSHA != "" && !validCommitSHA(a.HeadSHA) {
		return invalidRequest("head_sha must be a full commit SHA")
	}
	return nil
}

// transientCheckFailure reports a failure of one poll that a later poll may not repeat: the connection
// failed, GitHub did not answer in time, was rate-limited, or answered a server error. An invalid token, a
// missing right, or a missing pull request will not change by waiting.
func transientCheckFailure(err error) bool {
	var failure *provider.Error
	if !errors.As(err, &failure) {
		return false
	}
	switch failure.Class {
	case provider.ClassTimeout, provider.ClassUnreachable, provider.ClassRateLimited:
		return true
	case provider.ClassProviderError:
		return failure.Original != nil && failure.Original.Status >= 500
	}
	return false
}

// finishedWait maps the evaluation of one poll to the result that ends the wait, or "" to keep waiting.
func finishedWait(overall string) string {
	switch overall {
	case "success":
		return waitPass
	case "failure":
		return waitFail
	}
	return ""
}

// waitForChecks polls the checks of the pull request until they finish, the head commit changes, or the limit
// passes.
func (c *Client) waitForChecks(ctx context.Context, a *pullArguments) (*PullRequestChecksWait, error) {
	expect, rulesRead := &checkExpectation{}, false
	end, err := pollChecks(ctx, "wait for pull request checks", a.HeadSHA, expect,
		func(ctx context.Context) (string, *commitChecks, error) {
			pull, read, err := c.headChecks(ctx, a)
			if err != nil {
				return "", nil, err
			}
			if !rulesRead {
				// The base is known only from the first read; the rules are read once, not per poll.
				rulesRead = true
				if expect.names, err = c.requiredChecks(ctx, pull.Base.Ref); err != nil {
					return "", nil, err
				}
			}
			return pull.Head.SHA, read, nil
		})
	if err != nil {
		return nil, err
	}
	if end.result == waitHeadChanged {
		return &PullRequestChecksWait{Number: a.Number, Result: waitHeadChanged, HeadSHA: end.sha,
			CurrentHeadSHA: end.currentSHA, Checks: []CheckEntry{}, Polls: end.polls}, nil
	}
	return &PullRequestChecksWait{Number: a.Number, Result: end.result, HeadSHA: end.sha, Checks: end.checks.Checks,
		Truncated: end.checks.Truncated, Polls: end.polls}, nil
}

// checksWaitEnd is how a wait ended: the result, the commit awaited, the commit read instead with
// head-changed, the last checks read at the awaited commit otherwise, and how often they were read.
type checksWaitEnd struct {
	result, sha, currentSHA string
	checks                  *commitChecks
	polls                   int
}

// checkExpectation names the check runs a wait must see before it may answer pass or none. The zero value
// expects nothing. A name matches a check run of that name or a commit status of that context, so a caller can
// name a required check without knowing which of the two reports it.
type checkExpectation struct {
	// names are the checks that must all have reported.
	names []string
	// anyRun expects at least one check run, for a caller whose filter selects runs without naming them.
	anyRun bool
}

// met reports whether everything expected has reported in the checks read.
func (e checkExpectation) met(read *commitChecks) bool {
	if e.anyRun && len(read.Runs) == 0 {
		return false
	}
	for _, name := range e.names {
		if !slices.Contains(read.Runs, name) && !slices.Contains(read.Contexts, name) {
			return false
		}
	}
	return true
}

// waitTiming reads the poll interval, the deadline, and the result at the deadline from the context: the
// broker's call waits one slice and answers pending; a command that carries wait options waits their limit
// and answers timeout.
func waitTiming(ctx context.Context) (interval time.Duration, deadline time.Time, atLimit string) {
	interval, limit, atLimit := checksWaitInterval, checksWaitSlice, waitPending
	deadline = checksWaitNow()
	if options, ok := capability.WaitFrom(ctx); ok && options.Limit > 0 {
		limit, atLimit = options.Limit, waitTimeout
		if options.Interval > 0 {
			interval = options.Interval
		}
	}
	deadline = deadline.Add(limit)
	if atLimit == waitPending {
		// The broker's call must end before its own deadline, whatever the secret and the first poll cost.
		if due, ok := ctx.Deadline(); ok && due.Add(-checksWaitMargin).Before(deadline) {
			deadline = due.Add(-checksWaitMargin)
		}
	}
	return interval, deadline, atLimit
}

// judgePoll maps one poll to the result that ends the wait, or "" to keep waiting, and counts in empty the
// polls in a row that found no check. While expect is unmet, an empty poll is not counted and only fail ends
// the wait.
func judgePoll(got *commitChecks, expect *checkExpectation, empty *int) string {
	unmet := !expect.met(got)
	if got.Overall != "none" || unmet {
		*empty = 0
	} else if *empty++; *empty >= checksWaitNonePolls {
		return waitNone
	}
	if result := finishedWait(got.Overall); !unmet || result == waitFail {
		return result
	}
	return ""
}

// pollChecks polls the checks until they finish, the commit poll reads differs from the wanted one, or the
// limit passes. wanted is the commit poll first reads when empty. While expect is unmet, an empty poll does
// not count toward none and the wait cannot end with pass, but fail still ends it at once. op names the wait
// in the error of an ended context.
func pollChecks(ctx context.Context, op, wanted string, expect *checkExpectation,
	poll func(context.Context) (string, *commitChecks, error)) (*checksWaitEnd, error) {
	interval, deadline, atLimit := waitTiming(ctx)

	var last *commitChecks
	var failure error
	polls, empty, failures := 0, 0, 0
	for {
		polls++
		sha, got, err := poll(ctx)
		switch {
		case err != nil:
			if ctx.Err() != nil || !transientCheckFailure(err) {
				return nil, err
			}
			failure = err
			if failures++; failures >= checksWaitFailures {
				return nil, err
			}
		default:
			failures = 0
			if wanted == "" {
				wanted = sha
			}
			if sha != wanted {
				return &checksWaitEnd{result: waitHeadChanged, sha: wanted, currentSHA: sha, polls: polls}, nil
			}
			last = got
			if result := judgePoll(got, expect, &empty); result != "" {
				return &checksWaitEnd{result: result, sha: wanted, checks: got, polls: polls}, nil
			}
		}
		if checksWaitNow().Add(interval).After(deadline) {
			if last == nil {
				return nil, failure
			}
			return &checksWaitEnd{result: atLimit, sha: wanted, checks: last, polls: polls}, nil
		}
		if !checksWaitPause(ctx, interval) {
			return nil, provider.Waited(op, "GitHub", ctx.Err())
		}
	}
}

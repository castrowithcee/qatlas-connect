package googlesearchconsole

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

const unclearNote = "outcome of the change is unknown"

// TestChangeReportsAnUnclearOutcome covers every changing tool: a change that may have reached Google says so
// and is sent once, a clear refusal does not say so.
func TestChangeReportsAnUnclearOutcome(t *testing.T) {
	fail := func(err error) func(*http.Request, int) (*http.Response, error) {
		return func(*http.Request, int) (*http.Response, error) { return nil, err }
	}
	answers := []struct {
		name    string
		answer  func(*http.Request, int) (*http.Response, error)
		unclear bool
	}{
		{"timeout", fail(context.DeadlineExceeded), true},
		{"connection error", fail(errors.New("connection lost")), true},
		{"503", reply(http.StatusServiceUnavailable, errorObject(503, "UNAVAILABLE", "")), true},
		{"403", reply(http.StatusForbidden, errorObject(403, "PERMISSION_DENIED", "")), false},
		{"429", reply(http.StatusTooManyRequests, errorObject(429, "RESOURCE_EXHAUSTED", "")), false},
	}
	calls := []struct{ id, connection, args string }{
		{indexingPublishID, "index", `{"url":"` + jobURL + `","type":"URL_UPDATED"}`},
		{indexingPublishBatchID, "index", notificationsArgument(jobURLs(2), urlUpdated)},
	}
	for _, c := range changes {
		calls = append(calls, struct{ id, connection, args string }{c.id, "edit", c.args})
	}
	for _, a := range answers {
		for _, call := range calls {
			t.Run(a.name+" "+call.id, func(t *testing.T) {
				env := newEnvironment(t, nil)
				env.fake.answer = a.answer
				_, err := env.change(t, call.id, call.connection, call.args)
				if err == nil || strings.Contains(err.Error(), unclearNote) != a.unclear {
					t.Errorf("error = %v, want the unknown outcome named: %t", err, a.unclear)
				}
				if sent, _ := env.fake.calls(); len(sent) != 1 {
					t.Errorf("%d requests, want 1", len(sent))
				}
			})
		}
	}
}

// TestUnsentChangeReportsNoUnclearOutcome ends a change while it waits for the access token another call
// obtains, so its own request never leaves.
func TestUnsentChangeReportsNoUnclearOutcome(t *testing.T) {
	env := newEnvironment(t, nil)
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	env.fake.tokenAnswer = func(int) (int, string) {
		close(started)
		<-release
		return http.StatusOK, `{"access_token":"` + accessPrefix + `1","token_type":"Bearer","expires_in":3600}`
	}
	request := application.InvokeRequest{Operation: changes[0].id, Connection: "edit",
		Arguments: json.RawMessage(changes[0].args), Confirmed: true}
	go func() {
		defer close(done)
		_, _ = env.core.Invoke(context.Background(), request)
	}()
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := env.core.Invoke(ctx, request)
	close(release)
	<-done
	if err == nil || !strings.Contains(err.Error(), "did not answer in time") || strings.Contains(err.Error(), unclearNote) {
		t.Errorf("error = %v", err)
	}
}

func TestChangeWithAnUnreadableAnswerReportsAnUnclearOutcome(t *testing.T) {
	for _, body := range []string{"<html>", `{"a":`} {
		env := newEnvironment(t, nil)
		env.fake.answer = reply(http.StatusOK, body)
		if _, err := env.change(t, changes[0].id, "edit", changes[0].args); err == nil ||
			!strings.Contains(err.Error(), unclearNote) {
			t.Errorf("%s: error = %v", body, err)
		}
	}
}

func TestReadNeverReportsAnUnclearChange(t *testing.T) {
	env := newEnvironment(t, nil)
	env.fake.answer = reply(http.StatusServiceUnavailable, errorObject(503, "UNAVAILABLE", ""))
	for id, args := range map[string]string{
		sitesListID:             `{}`,
		indexingMetadataID:      `{"url":"` + jobURL + `"}`,
		indexingMetadataBatchID: urlsArgument(jobURLs(2)),
	} {
		if _, err := env.change(t, id, "all", args); err == nil || strings.Contains(err.Error(), unclearNote) {
			t.Errorf("%s: error = %v", id, err)
		}
	}
}

func TestPublishBatchEntryReportsAnUnclearOutcome(t *testing.T) {
	env := newEnvironment(t, nil)
	env.fake.answer = batchReply(failedPart(1, http.StatusServiceUnavailable, errorObject(503, "UNAVAILABLE", "")),
		failedPart(2, http.StatusForbidden, errorObject(403, "PERMISSION_DENIED", "")))
	result, err := env.change(t, indexingPublishBatchID, "index", notificationsArgument(jobURLs(2), urlUpdated))
	if err != nil {
		t.Fatal(err)
	}
	for i, unclear := range []bool{true, false} {
		message := result["entries"].([]any)[i].(map[string]any)["error"].(map[string]any)["message"].(string)
		if strings.Contains(message, unclearNote) != unclear {
			t.Errorf("entry %d: message = %q", i, message)
		}
	}
}

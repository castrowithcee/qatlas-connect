package dav

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// writeUncertain is appended to a failure of a write whose request may have reached the server. The write
// is never repeated.
const writeUncertain = "; the change may have taken effect, read it before repeating it"

// writeKind names what a write changes, for its Content-Type and its messages.
type writeKind struct{ noun, collection, contentType string }

var (
	eventKind   = writeKind{"event", "calendar", "text/calendar; charset=utf-8"}
	contactKind = writeKind{"contact", "address book", "text/vcard; charset=utf-8"}
	taskKind    = writeKind{"task", "calendar", "text/calendar; charset=utf-8"}
)

func errPrecondition(op, noun string) error {
	return provider.Fail(op, "the "+noun+" no longer matches the etag (precondition failed), nothing was changed; read it again")
}

// mutate is the single write path. It sends exactly one PUT or DELETE and never repeats it. With an empty
// match the request carries If-None-Match: *, otherwise If-Match with the validated entity tag. A failure
// that leaves the outcome open carries writeUncertain.
func (c *Client) mutate(ctx context.Context, op string, kind writeKind, method string, segments []string,
	match, body string) (http.Header, error) {
	if err := c.Limiter.Wait(ctx); err != nil {
		return nil, provider.Waited(op, c.Server.subject(), err)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Server.Origin+pathOf(segments, false), strings.NewReader(body))
	if err != nil {
		return nil, provider.Fail(op, "the request could not be built")
	}
	req.ContentLength = int64(len(body))
	req.Header.Set("Authorization", c.Auth)
	req.Header.Set("Accept", "application/xml")
	if method == methodPut {
		req.Header.Set("Content-Type", kind.contentType)
	}
	if match == "" {
		req.Header.Set("If-None-Match", "*")
	} else {
		req.Header.Set("If-Match", `"`+match+`"`)
	}
	response, err := c.HTTP.Do(req)
	if err != nil {
		failure := provider.Transport(op, c.Server.subject(), err)
		if failure.MayHaveArrived() {
			failure.Message += writeUncertain
		}
		return nil, failure
	}
	defer response.Body.Close()
	return c.writeOutcome(op, kind, method, match, response)
}

// writeOutcome maps the answer to a write.
func (c *Client) writeOutcome(op string, kind writeKind, method, match string, response *http.Response) (http.Header, error) {
	switch status := response.StatusCode; {
	case status == http.StatusPreconditionFailed:
		failure := errPrecondition(op, kind.noun)
		if match == "" {
			failure = provider.Fail(op, "a "+kind.noun+" with this id already exists, nothing was written")
		}
		withOriginal(failure, response)
		return nil, failure
	case status == http.StatusForbidden:
		failure := &provider.Error{Class: provider.ClassPermission, Op: op,
			Message: c.Identity + " may not change this " + kind.collection}
		withOriginal(failure, response)
		return nil, failure
	case status >= 500:
		failure := c.Status(op, status)
		var providerErr *provider.Error
		if errors.As(failure, &providerErr) {
			providerErr.Message += writeUncertain
		}
		withOriginal(failure, response)
		return nil, failure
	case status >= 300:
		return nil, c.statusBody(op, response)
	case status == http.StatusOK || status == http.StatusNoContent || (status == http.StatusCreated && method == methodPut):
		return response.Header, nil
	}
	return nil, provider.InvalidResponse(op, c.Server.subject()+" answered the change with an unexpected status"+writeUncertain)
}

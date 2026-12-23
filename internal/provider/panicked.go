package provider

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
)

// ErrPanicked stands for a panic in provider code. It never repeats what the panic said, which may hold a
// secret or an answer of the provider.
var ErrPanicked = errors.New("provider code ended unexpectedly")

type bodyPanicKey struct{}

// WatchBodies returns a context whose requests report a panic of their body to panicked. Without it only the
// error of the request would remain, which a provider takes for a server it could not reach.
func WatchBodies(ctx context.Context) (watched context.Context, panicked func() bool) {
	mark := new(atomic.Bool)
	return context.WithValue(ctx, bodyPanicKey{}, mark), mark.Load
}

func bodyMark(ctx context.Context) *atomic.Bool {
	if mark, ok := ctx.Value(bodyPanicKey{}).(*atomic.Bool); ok {
		return mark
	}
	return new(atomic.Bool)
}

// guardBody returns req with a body whose panic becomes an error: net/http reads a body in a goroutine of its
// own, where no caller could recover. http.NoBody stays as it is, because net/http compares it by identity.
func guardBody(req *http.Request) *http.Request {
	if req.Body == nil || req.Body == http.NoBody {
		return req
	}
	mark := bodyMark(req.Context())
	guarded := *req
	guarded.Body = &guardedBody{req.Body, mark}
	if req.GetBody != nil {
		guarded.GetBody = func() (body io.ReadCloser, err error) {
			defer recoverBody(mark, &err)
			// After a panic it is unclear what the server got, so net/http must not send the request again.
			if mark.Load() {
				return nil, ErrPanicked
			}
			if body, err = req.GetBody(); err != nil || body == http.NoBody {
				return body, err
			}
			return &guardedBody{body, mark}, nil
		}
	}
	return &guarded
}

type guardedBody struct {
	body io.ReadCloser
	mark *atomic.Bool
}

func (b *guardedBody) Read(p []byte) (n int, err error) {
	defer recoverBody(b.mark, &err)
	return b.body.Read(p)
}

func (b *guardedBody) Close() (err error) {
	defer recoverBody(b.mark, &err)
	return b.body.Close()
}

// recoverBody must be deferred itself: recover works only in the deferred function.
func recoverBody(mark *atomic.Bool, err *error) {
	if recover() != nil {
		mark.Store(true)
		*err = ErrPanicked
	}
}

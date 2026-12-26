package membudget

import (
	"context"
	"io"
	"net"
	"net/http"
	"time"
)

// maxRead bounds one read, since what it returns is counted only afterwards.
const maxRead = 64 << 10

// RoundTrip is rt.RoundTrip for a request of the call its context belongs to. Its answer counts as it is read, and
// until the call sends its next request: then the call has decoded it.
func RoundTrip(req *http.Request, rt http.RoundTripper) (*http.Response, error) {
	s := From(req.Context())
	if s == nil {
		return rt.RoundTrip(req)
	}
	ctx, cancel := context.WithCancel(req.Context())
	s.ask(req)
	resp, err := rt.RoundTrip(req.WithContext(ctx))
	s.answered()
	if err != nil {
		cancel()
		return nil, err
	}
	resp.Body = &answer{source: source{share: s, ctx: req.Context(), r: resp.Body, stop: cancel}, body: resp.Body}
	return resp, nil
}

// ask forgets the requests before req and counts the body of req, unless it is read from elsewhere while it is
// sent.
func (s *Share) ask(req *http.Request) {
	s.budget.mu.Lock()
	defer s.budget.mu.Unlock()
	s.asking++
	s.active = time.Now()
	s.forget()
	if req.GetBody != nil && req.ContentLength > 0 && !s.released {
		s.done = req.ContentLength
		s.add(s.done)
	}
}

func (s *Share) answered() {
	s.budget.mu.Lock()
	defer s.budget.mu.Unlock()
	s.asking--
	s.active = time.Now()
}

// forget gives back what belongs to requests that are over. The caller holds budget.mu.
func (s *Share) forget() {
	if s.released || s.done == 0 {
		return
	}
	s.add(-s.done)
	s.done = 0
	s.budget.signal()
}

// Pause says that the call of ctx is about to wait for another call, so that one can read on.
func Pause(ctx context.Context) {
	s := From(ctx)
	if s == nil {
		return
	}
	s.budget.mu.Lock()
	defer s.budget.mu.Unlock()
	s.forget()
	if s.budget.ahead == s {
		s.budget.ahead = nil
		s.budget.signal()
	}
}

// PassedOn says that what the call read of its open answers has left the memory, for a file.
func PassedOn(ctx context.Context) {
	s := From(ctx)
	if s == nil {
		return
	}
	s.budget.mu.Lock()
	defer s.budget.mu.Unlock()
	if s.released || s.open == 0 {
		return
	}
	s.add(-s.open)
	s.open = 0
	s.budget.signal()
}

// Reader returns r for a call that reads it as a whole and keeps it to its end, such as an upload.
func Reader(ctx context.Context, r io.Reader) io.Reader {
	s := From(ctx)
	if s == nil {
		return r
	}
	return &upload{source: source{share: s, ctx: ctx, r: r}}
}

// Conn returns conn, whose service a call talks to without HTTP. What it sends counts like an answer, until the
// connection is closed and another one opened.
func Conn(ctx context.Context, conn net.Conn) net.Conn {
	s := From(ctx)
	if s == nil {
		return conn
	}
	s.budget.mu.Lock()
	defer s.budget.mu.Unlock()
	s.forget()
	return &connection{Conn: conn, answer: answer{body: conn,
		source: source{share: s, ctx: ctx, r: conn, stop: func() { _ = conn.Close() }}}}
}

// source is something a call reads.
type source struct {
	share *Share
	ctx   context.Context
	r     io.Reader
	// stop ends a read that waits for a silent service.
	stop func()
}

// read reads at most maxRead bytes and hands their number to count, which holds budget.mu.
func (r *source) read(p []byte, count func(n int64) error) (int, error) {
	s := r.share
	s.budget.mu.Lock()
	s.reading++
	s.active, s.stop = time.Now(), r.stop
	s.budget.mu.Unlock()

	n, err := r.r.Read(p[:min(len(p), maxRead)])

	s.budget.mu.Lock()
	defer s.budget.mu.Unlock()
	s.reading--
	s.stop = nil
	if n > 0 {
		if err := count(int64(n)); err != nil {
			return 0, err
		}
	}
	if err != nil && err != io.EOF && s.stalled {
		err = errStalled
	}
	return n, err
}

// answer is what a service sends.
type answer struct {
	source
	body io.Closer
}

func (a *answer) Read(p []byte) (int, error) {
	s := a.share
	return a.read(p, func(n int64) error {
		if err := s.take(a.ctx, n, freeBytes-s.open); err != nil {
			return err
		}
		if !s.released {
			s.open += n
		}
		return nil
	})
}

func (a *answer) Close() error {
	s := a.share
	s.budget.mu.Lock()
	s.done += s.open
	s.open = 0
	s.budget.mu.Unlock()
	err := a.body.Close()
	a.stop()
	return err
}

type connection struct {
	net.Conn
	answer answer
}

func (c *connection) Read(p []byte) (int, error) { return c.answer.Read(p) }
func (c *connection) Close() error               { return c.answer.Close() }

// upload is what a call reads from its caller and keeps.
type upload struct {
	source
	size int64
}

func (u *upload) Read(p []byte) (int, error) {
	return u.read(p, func(n int64) error {
		u.size += n
		return u.share.take(u.ctx, n, freeBytes-u.size+n)
	})
}

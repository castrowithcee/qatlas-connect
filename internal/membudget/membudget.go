// Package membudget bounds what the tool calls that run in one process hold in memory together: their arguments,
// the uploads they read as a whole, and the answers of their providers, all as raw bytes. Only the vault process
// has a budget. A call without a share of one, as in every other process, reads as if this package were not there.
//
// While the budget is used up one call reads on, up to its own limits, so no call ever waits for memory that only
// itself or another waiting call could free. The others wait within their time. That call gives way once it
// receives nothing: its service is silent, or it does something else for long. What its service sent stays in
// memory, so past a ceiling the calls whose services stay silent end with a timeout.
package membudget

import (
	"context"
	"runtime/debug"
	"sync"
	"time"
)

const (
	// freeBytes is how much of one answer is read whatever the others hold. The answers other calls may wait for,
	// such as one with an access token, are smaller, so a call that waits here never holds up another one.
	freeBytes = 256 << 10
	// silence is how long a service sends nothing until its call gives way to another one.
	silence = time.Second
	// patience is how long a service sends nothing until its answer may end to make room.
	patience = 10 * time.Second
	// workTime is how long a call that is not reading, but at work on what it read, keeps others from reading on.
	workTime = 15 * time.Second
	// recheck is how often a waiting call looks whether another one gave way.
	recheck = 100 * time.Millisecond
	// trimBytes is the use from which on the memory goes back to the system once no call runs.
	trimBytes = 8 << 20
)

// Budget is the memory of all calls of a process.
type Budget struct {
	limit, ceiling              int64
	silence, patience, workTime time.Duration // the constants, but for a test

	mu   sync.Mutex
	used int64
	peak int64
	// ahead is the call that reads on while the budget is used up.
	ahead  *Share
	shares map[*Share]struct{}
	// changed is closed and replaced when a waiting call may go on.
	changed chan struct{}

	// alone is held by the one call that makes a large result; see Alone.
	alone sync.Mutex
}

// New returns a budget of limit bytes. largest is the largest answer a call may read: with it on top of the budget
// the calls reach the ceiling.
func New(limit, largest int64) *Budget {
	return &Budget{limit: limit, ceiling: limit + largest, silence: silence, patience: patience, workTime: workTime,
		shares: map[*Share]struct{}{}, changed: make(chan struct{})}
}

// Share is what one call holds of a Budget. The zero of it, a nil Share, bounds nothing.
type Share struct {
	budget *Budget

	// The rest is guarded by budget.mu.

	// held is all the call holds. open is the part of it that belongs to answers being read, done the part that
	// belongs to requests that are over.
	held, open, done int64
	waiting          bool
	// asking counts the requests that wait for their answer, reading the reads of an answer.
	asking, reading int
	// active is when the call last received something or began to read.
	active time.Time
	// stop ends the read of an answer under way; nil while there is none.
	stop func()
	// stalled is set once stop was called, expired once a wait for memory outlasted its time.
	stalled, expired, released bool
}

type shareKey struct{}

// With returns ctx for the work of the call that holds s.
func With(ctx context.Context, s *Share) context.Context {
	return context.WithValue(ctx, shareKey{}, s)
}

// From returns the share of the call ctx belongs to, nil for none.
func From(ctx context.Context) *Share {
	s, _ := ctx.Value(shareKey{}).(*Share)
	return s
}

// Admit waits until n bytes, the arguments of a new call, fit into the budget and returns its share, which holds
// them. The error is that of ctx.
func (b *Budget) Admit(ctx context.Context, n int64) (*Share, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for b.used > 0 && b.used+n > b.limit {
		if err := b.wait(ctx); err != nil {
			return nil, err
		}
	}
	s := &Share{budget: b, active: time.Now()}
	b.shares[s] = struct{}{}
	s.add(n)
	return s, nil
}

// wait gives up b.mu until something may have changed or ctx ended.
func (b *Budget) wait(ctx context.Context) error {
	changed := b.changed
	b.mu.Unlock()
	defer b.mu.Lock()
	timer := time.NewTimer(recheck)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-changed:
	case <-timer.C:
	}
	return ctx.Err()
}

func (b *Budget) signal() {
	close(b.changed)
	b.changed = make(chan struct{})
}

// Alone runs f, which turns what the call of ctx read into its result and takes a multiple of that memory
// meanwhile. The calls that hold much do so one after another. f must not wait for anything.
func Alone(ctx context.Context, f func()) {
	if s := From(ctx); s != nil && s.holdsMuch() {
		s.budget.alone.Lock()
		defer s.budget.alone.Unlock()
	}
	f()
}

func (s *Share) holdsMuch() bool {
	s.budget.mu.Lock()
	defer s.budget.mu.Unlock()
	return s.held > freeBytes
}

// Release gives back all the call holds. Its goroutine must have ended.
func (s *Share) Release() {
	if s == nil {
		return
	}
	b := s.budget
	b.mu.Lock()
	defer b.mu.Unlock()
	if s.released {
		return
	}
	s.released = true
	delete(b.shares, s)
	s.add(-s.held)
	if b.ahead == s {
		b.ahead = nil
	}
	b.signal()
	if len(b.shares) == 0 && b.peak >= trimBytes {
		b.peak = 0
		go debug.FreeOSMemory()
	}
}

// Expired reports whether an answer or an upload of the call ended because others held the memory: the call waited
// for it until its time was over, or its service was silent meanwhile.
func (s *Share) Expired() bool {
	if s == nil {
		return false
	}
	s.budget.mu.Lock()
	defer s.budget.mu.Unlock()
	return s.expired || s.stalled
}

func (s *Share) add(n int64) {
	s.held += n
	s.budget.used += n
	s.budget.peak = max(s.budget.peak, s.budget.used)
}

// take adds n bytes the call just received, once they fit or the call may read on. free is what it may add in any
// case. The caller holds budget.mu.
func (s *Share) take(ctx context.Context, n, free int64) error {
	b := s.budget
	s.active = time.Now()
	defer func() { s.waiting = false }()
	for !s.released && !s.stalled && n > free && b.used+n > b.limit && !b.goesAhead(s, n) {
		s.waiting = true
		if err := b.wait(ctx); err != nil {
			s.expired = s.expired || err == context.DeadlineExceeded
			return err
		}
	}
	switch {
	case s.released:
		return nil
	case s.stalled:
		return errStalled
	}
	s.active = time.Now()
	s.add(n)
	return nil
}

// goesAhead reports whether s, which received n bytes more than the budget has left, is the call that reads on.
// Where several could, it is the one that holds most, so as few as possible hold a part of a large answer.
func (b *Budget) goesAhead(s *Share, n int64) bool {
	now := time.Now()
	if b.ahead != s {
		if b.ahead != nil && !b.ahead.givesWay(now) {
			return false
		}
		for other := range b.shares {
			if other != s && other.waiting && other.held > s.held {
				return false
			}
		}
	}
	b.ahead = nil
	if !b.makesRoom(s, n, now) {
		return false
	}
	b.ahead = s
	return true
}

func (s *Share) givesWay(now time.Time) bool {
	limit := s.budget.workTime
	if s.asking > 0 || s.reading > 0 {
		limit = s.budget.silence
	}
	return now.Sub(s.active) > limit
}

// makesRoom reports whether s may go on with n bytes more. Below the ceiling it may. Beyond it the answers of
// services that were silent for long end, those that hold most first, and a call that has read little so far waits
// for one that has read much and whose service may still go on.
func (b *Budget) makesRoom(s *Share, n int64, now time.Time) bool {
	over := b.used + n - b.ceiling
	for other := range b.shares {
		if other.stalled {
			over -= other.held
		}
	}
	for over > 0 {
		var most *Share
		for other := range b.shares {
			if other != s && !other.stalled && other.stop != nil && (most == nil || other.held > most.held) {
				most = other
			}
		}
		switch {
		case most == nil:
			return true
		case now.Sub(most.active) <= b.patience:
			return most.held <= 2*s.held
		}
		most.stalled = true
		over -= most.held
		go most.stop() // closing a connection may take a moment
	}
	return true
}

// stalledError is a timeout for everything that asks (net.Error).
type stalledError struct{}

func (stalledError) Error() string {
	return "the service stopped sending while other calls needed the memory"
}
func (stalledError) Timeout() bool   { return true }
func (stalledError) Temporary() bool { return true }

var errStalled error = stalledError{}

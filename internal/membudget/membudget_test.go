package membudget

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

const (
	kib = 1 << 10
	mib = 1 << 20
)

// quick is a budget of limit bytes, answers of at most 8 MiB, and short times.
func quick(limit int64) *Budget {
	b := New(limit, 8*mib)
	b.silence, b.patience, b.workTime = 200*time.Millisecond, 400*time.Millisecond, 400*time.Millisecond
	return b
}

func withTimeout(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func (b *Budget) inUse() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.used
}

func admit(t *testing.T, b *Budget, n int64) (*Share, context.Context) {
	t.Helper()
	ctx := withTimeout(t)
	s, err := b.Admit(ctx, n)
	if err != nil {
		t.Fatalf("Admit(%d) = %v", n, err)
	}
	return s, With(ctx, s)
}

// roundTrip answers a request with body.
type roundTrip func(req *http.Request) (io.ReadCloser, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	body, err := f(req)
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
}

// open sends a request of the call of ctx that body answers. The body ends with the context of the request, as one
// of net/http does.
func open(t *testing.T, ctx context.Context, body io.Reader) io.ReadCloser {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://service.example.invalid", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := RoundTrip(req, roundTrip(func(req *http.Request) (io.ReadCloser, error) {
		if pipe, ok := body.(*io.PipeReader); ok {
			context.AfterFunc(req.Context(), func() { _ = pipe.CloseWithError(req.Context().Err()) })
		}
		return io.NopCloser(body), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	return resp.Body
}

// readAll reads body beside the test.
func readAll(body io.Reader) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, body)
		done <- err
	}()
	return done
}

func want(t *testing.T, name string, done <-chan error, target error) {
	t.Helper()
	select {
	case err := <-done:
		if !errors.Is(err, target) {
			t.Errorf("%s ended with %v, want %v", name, err, target)
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("%s did not end", name)
	}
}

func wantWaiting(t *testing.T, name string, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		t.Fatalf("%s ended with %v, want it to wait", name, err)
	case <-time.After(150 * time.Millisecond):
	}
}

func TestACallIsAdmittedOnceItsArgumentsFit(t *testing.T) {
	b := quick(mib)
	first, _ := admit(t, b, 700*kib)
	short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if s, err := b.Admit(short, 400*kib); s != nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Admit() = %v, %v, want the end of its time", s, err)
	}
	small, _ := admit(t, b, 100*kib)
	admitted := make(chan error, 1)
	go func() {
		s, err := b.Admit(withTimeout(t), 400*kib)
		s.Release()
		admitted <- err
	}()
	wantWaiting(t, "the call", admitted)
	first.Release()
	first.Release()
	want(t, "the call", admitted, nil)
	small.Release()
	if used := b.inUse(); used != 0 {
		t.Errorf("%d bytes in use after all calls, want none", used)
	}
	alone, _ := admit(t, b, 5*mib)
	alone.Release()
}

// While the budget is used up, a call that receives data reads its largest answer to the end, and the others wait
// for what it holds.
func TestOneCallReadsOnWhileTheOthersWait(t *testing.T) {
	b := quick(mib)
	arguments, _ := admit(t, b, 900*kib)
	defer arguments.Release()
	large, largeCtx := admit(t, b, 1)
	other, otherCtx := admit(t, b, 1)
	defer other.Release()

	body := open(t, largeCtx, bytes.NewReader(make([]byte, 8*mib)))
	want(t, "the largest answer", readAll(body), nil)
	waiting := readAll(open(t, otherCtx, bytes.NewReader(make([]byte, mib))))
	// The call works on its answer, and keeps the others waiting for a while.
	wantWaiting(t, "the other answer", waiting)
	if used := b.inUse(); used < 8*mib || used > 10*mib {
		t.Errorf("%d bytes in use, want the largest answer and little else", used)
	}
	large.Release()
	want(t, "the other answer", waiting, nil)
}

// A call whose service is silent gives way, and goes on once it is its turn again.
func TestACallWithASilentServiceGivesWay(t *testing.T) {
	b := quick(mib)
	first, firstCtx := admit(t, b, 900*kib)
	second, secondCtx := admit(t, b, 1)
	pipe, service := io.Pipe()
	silent := readAll(open(t, firstCtx, pipe))
	_, _ = service.Write(make([]byte, 2*mib))

	want(t, "the other answer", readAll(open(t, secondCtx, bytes.NewReader(make([]byte, 4*mib)))), nil)
	go func() {
		_, _ = service.Write(make([]byte, 2*mib))
		_ = service.Close()
	}()
	second.Release()
	want(t, "the answer that paused", silent, nil)
	first.Release()
	if used := b.inUse(); used != 0 {
		t.Errorf("%d bytes in use after all calls, want none", used)
	}
}

// Past the ceiling a service that stays silent loses its call, which ends with a timeout.
func TestPastTheCeilingSilentAnswersEnd(t *testing.T) {
	b := quick(mib)
	silent, silentCtx := admit(t, b, 1)
	defer silent.Release()
	reading, readingCtx := admit(t, b, 1)
	defer reading.Release()
	pipe, service := io.Pipe()
	stopped := readAll(open(t, silentCtx, pipe))
	_, _ = service.Write(make([]byte, 6*mib))

	done := readAll(open(t, readingCtx, bytes.NewReader(make([]byte, 7*mib))))
	select {
	case err := <-stopped:
		var timeout net.Error
		if !errors.As(err, &timeout) || !timeout.Timeout() || !silent.Expired() {
			t.Errorf("the silent answer ended with %v, want a timeout", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the silent answer did not end")
	}
	want(t, "the other answer", done, nil)
	if reading.Expired() {
		t.Error("the call that read on expired")
	}
}

// Many calls with answers beyond the budget all end, whatever pauses their services make.
func TestCallsNeverBlockEachOther(t *testing.T) {
	b := quick(mib)
	results := make(chan error, 16)
	for i := range cap(results) {
		s, ctx := admit(t, b, 10*kib)
		go func() {
			var err error
			for range 3 {
				pipe, service := io.Pipe()
				body := open(t, ctx, pipe)
				go func() {
					for range 4 {
						_, _ = service.Write(make([]byte, 200*kib))
						time.Sleep(time.Duration(i) * time.Millisecond)
					}
					_ = service.Close()
				}()
				_, readErr := io.Copy(io.Discard, body)
				err = errors.Join(err, readErr, body.Close())
			}
			s.Release()
			results <- err
		}()
	}
	for range cap(results) {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if used := b.inUse(); used != 0 {
		t.Errorf("%d bytes in use after all calls, want none", used)
	}
}

func TestAWaitForMemoryEndsWithItsContext(t *testing.T) {
	for _, expired := range []bool{false, true} {
		b := quick(mib)
		b.silence = time.Hour
		ahead, aheadCtx := admit(t, b, mib/2)
		s, ctx := admit(t, b, mib/2)
		pipe, service := io.Pipe()
		_ = readAll(open(t, aheadCtx, pipe))
		_, _ = service.Write(make([]byte, mib))

		ctx, cancel := context.WithCancel(ctx)
		if expired {
			ctx, cancel = context.WithTimeout(ctx, 100*time.Millisecond)
		} else {
			time.AfterFunc(100*time.Millisecond, cancel)
		}
		_, err := io.Copy(io.Discard, open(t, ctx, bytes.NewReader(make([]byte, mib))))
		if !errors.Is(err, ctx.Err()) || err == nil || s.Expired() != expired {
			t.Errorf("a wait ended with %v, expired %t, want the end of its context, expired %t", err, s.Expired(), expired)
		}
		cancel()
		_ = service.Close()
		s.Release()
		ahead.Release()
	}
}

// What a call no longer holds stops counting: requests that are over, and what went on into a file.
func TestOnlyWhatIsHeldCounts(t *testing.T) {
	b := quick(100 * mib)
	s, ctx := admit(t, b, 100)
	read := func(size int, wantUsed int64) io.ReadCloser {
		t.Helper()
		body := open(t, ctx, bytes.NewReader(make([]byte, size)))
		_, _ = io.Copy(io.Discard, body)
		if used := b.inUse(); used != wantUsed {
			t.Errorf("%d bytes in use, want %d", used, wantUsed)
		}
		return body
	}
	_ = read(3*mib, 3*mib+100).Close()
	open := read(2*mib, 2*mib+100)
	PassedOn(ctx)
	if used := b.inUse(); used != 100 {
		t.Errorf("%d bytes in use after the file took the answer, want the arguments", used)
	}
	_ = open.Close()
	if _, err := io.ReadAll(Reader(ctx, bytes.NewReader(make([]byte, mib)))); err != nil {
		t.Fatal(err)
	}
	_ = read(mib, 2*mib+100).Close() // the upload stays
	Pause(ctx)
	if used := b.inUse(); used != mib+100 {
		t.Errorf("%d bytes in use before a wait for another call, want arguments and upload", used)
	}
	s.Release()
	_ = read(mib, 0).Close() // after its end a call holds nothing
}

func TestAConnectionCountsWhatItReceives(t *testing.T) {
	b := quick(100 * mib)
	s, ctx := admit(t, b, 0)
	defer s.Release()
	service, conn := net.Pipe()
	conn = Conn(ctx, conn)
	go func() {
		_, _ = service.Write(make([]byte, mib))
		_ = service.Close()
	}()
	if n, err := io.Copy(io.Discard, conn); n != mib || err != nil || b.inUse() != mib {
		t.Errorf("read %d bytes, %v, %d in use, want 1 MiB each", n, err, b.inUse())
	}
	if err := conn.Close(); err != nil {
		t.Error(err)
	}
	_ = Conn(ctx, conn)
	if used := b.inUse(); used != 0 {
		t.Errorf("%d bytes in use with the next connection, want none", used)
	}
}

func TestWithoutABudgetNothingIsCounted(t *testing.T) {
	ctx := context.Background()
	reader := bytes.NewReader([]byte("text"))
	_, conn := net.Pipe()
	if Reader(ctx, reader) != io.Reader(reader) || Conn(ctx, conn) != conn || From(ctx).Expired() {
		t.Error("a call without a share is changed")
	}
	Pause(ctx)
	PassedOn(ctx)
	From(ctx).Release()
	ran := false
	Alone(ctx, func() { ran = true })
	if !ran {
		t.Error("Alone() did not run")
	}
}

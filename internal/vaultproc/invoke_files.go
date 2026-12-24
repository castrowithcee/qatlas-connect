package vaultproc

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
	"time"

	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// A client opens the local files of its call itself. While the call runs, the process sends requests about them
// where the outcome will follow. A request is a line, fileMark, the size of its data and what it asks for, and then
// the data. The client sends its answer the same way, without the mark. The next request follows only after the
// answer, so neither side holds more than one piece of a file, and an answer needs no name.

const (
	// fileMark begins the line of a request. No outcome begins so.
	fileMark = "file "
	// MaxFileData bounds the data of a request about a local file and that of its answer.
	MaxFileData = 192 << 10
	// maxFileAnswer bounds the line of an answer.
	maxFileAnswer = 16 << 10
)

var (
	// errCallOver is what a handler gets that asks for a local file after the call gave up on it.
	errCallOver   = errors.New("the tool call has already ended")
	errFileAnswer = errors.New("the caller of the tool call sent no valid answer about its local file")
	errFileAsked  = errors.New("the vault process asked for a local file in a way this call cannot answer")
)

// CallFiles asks the client of one call for its local files.
type CallFiles struct {
	session *kitvaultproc.LongSession
	// ctx is the context of the session, callCtx that of the call, which ends no later.
	ctx, callCtx context.Context

	writing sync.Mutex
	// cut is set once a line did not arrive whole, over once no request may follow any more.
	cut, over bool

	asking  sync.Mutex // held from a request until its answer
	answers *bufio.Reader
	broken  error // why no answer can be read any more
}

// Ask sends the client a request about a local file with data and returns its answer, together with the n bytes of
// data in into. It waits for the answer even after the call was canceled, since the client may have finished a file.
func (f *CallFiles) Ask(request, data, into []byte) (answer []byte, n int, err error) {
	if f == nil {
		return nil, 0, errCallOver
	}
	f.asking.Lock()
	defer f.asking.Unlock()
	if f.broken != nil {
		return nil, 0, f.broken
	}
	if err := f.write(request, data); err != nil {
		return nil, 0, err
	}
	if answer, n, err = f.read(into); err != nil {
		f.broken = f.ended(err)
		return nil, 0, f.broken
	}
	return answer, n, nil
}

func (f *CallFiles) write(request, data []byte) error {
	f.writing.Lock()
	defer f.writing.Unlock()
	if f.over {
		return errCallOver
	}
	if f.cut {
		return f.ended(io.ErrClosedPipe)
	}
	err := f.put(fmt.Appendf(nil, "%s%d %s\n", fileMark, len(data), request))
	if err == nil && len(data) > 0 {
		err = f.put(data)
	}
	if err != nil {
		return f.ended(err)
	}
	return nil
}

// put writes to the client. After the end of the session it does not begin to, since the kit would cut the write off
// and the client would not get the code that ends the call. The caller holds f.writing.
func (f *CallFiles) put(data []byte) error {
	if err := f.ctx.Err(); err != nil {
		return err
	}
	_, err := f.session.Write(data)
	f.cut = err != nil
	return err
}

func (f *CallFiles) read(into []byte) (answer []byte, n int, err error) {
	if f.answers == nil {
		f.answers = bufio.NewReaderSize(f.session, maxFileAnswer)
	}
	line, err := f.answers.ReadSlice('\n')
	if err != nil {
		return nil, 0, err
	}
	n, answer, ok := readFileLine(line)
	if !ok || n > len(into) {
		return nil, 0, errFileAnswer
	}
	answer = bytes.Clone(answer) // line is valid only until the next read
	_, err = io.ReadFull(f.answers, into[:n])
	return answer, n, err
}

// ended turns err, with which the connection or the session failed, into the end of the call that is its cause.
func (f *CallFiles) ended(err error) error {
	if errors.Is(err, errFileAnswer) {
		return err
	}
	select {
	case <-f.ctx.Done():
		<-f.callCtx.Done()
		return f.callCtx.Err()
	case <-time.After(time.Second):
		return errFileAnswer
	}
}

// send sends a line of the call itself, unless an earlier one was cut off.
func (f *CallFiles) send(line []byte) {
	f.writing.Lock()
	defer f.writing.Unlock()
	f.sendLine(line)
}

func (f *CallFiles) sendLine(line []byte) {
	if !f.cut {
		_ = f.put(append(line, '\n'))
	}
}

// finish sends the outcome, after which a handler that still runs gets errCallOver.
func (f *CallFiles) finish(outcome []byte) {
	f.writing.Lock()
	defer f.writing.Unlock()
	f.over = true
	f.sendLine(outcome)
}

func (f *CallFiles) wasCut() bool {
	f.writing.Lock()
	defer f.writing.Unlock()
	return f.cut
}

// close returns once nothing uses the session any more. A request under way has its answer soon: the client gives it
// before it reads the outcome, and the end of the session ends the wait.
func (f *CallFiles) close() {
	f.writing.Lock()
	f.over = true
	f.writing.Unlock()
	f.asking.Lock()
	defer f.asking.Unlock()
	f.broken = errCallOver
}

// readFileLine splits a line into the size of the data that follows it and what it says.
func readFileLine(line []byte) (size int, text []byte, ok bool) {
	digits, text, ok := bytes.Cut(line, []byte(" "))
	if !ok {
		return 0, nil, false
	}
	size, err := strconv.Atoi(string(digits))
	return size, bytes.TrimSuffix(text, []byte("\n")), err == nil && size >= 0 && size <= MaxFileData
}

// awaitOutcome reads the outcome of the call and answers what the process asks about local files until then.
func (a *Answer) awaitOutcome(ctx context.Context, files FileAnswerer) ([]byte, error) {
	for {
		line, err := a.lines.ReadBytes('\n')
		asked, isFile := bytes.CutPrefix(line, []byte(fileMark))
		if err != nil || !isFile {
			return line, err
		}
		size, request, ok := readFileLine(asked)
		if !ok || files == nil {
			a.hangUp() // so the process ends the call and writes its log entry
			return nil, errFileAsked
		}
		if cap(a.fileData) < size {
			a.fileData = make([]byte, MaxFileData)
		}
		data := a.fileData[:size]
		if _, err := io.ReadFull(a.lines, data); err != nil {
			return nil, err
		}
		if err := a.answerFile(ctx, files, request, data); err != nil {
			return nil, err
		}
	}
}

// answerFile has files answer one request. A file system that hangs holds up the call no longer than its connection.
func (a *Answer) answerFile(ctx context.Context, files FileAnswerer, request, data []byte) error {
	awaited, cancel := context.WithCancel(ctx)
	defer cancel()
	// The process sends nothing more before it has the answer. Whatever comes earlier says that it gave up on it.
	next := make(chan struct{})
	go func() {
		defer close(next)
		_, _ = a.lines.Peek(1)
		cancel()
	}()
	type answered struct{ answer, data []byte }
	done := make(chan answered, 1)
	go func() {
		answer, data := files(awaited, request, data)
		done <- answered{answer, data}
	}()
	select {
	case got := <-done:
		_, err := a.call.Write(fmt.Appendf(nil, "%d %s\n", len(got.data), got.answer))
		if err == nil && len(got.data) > 0 {
			_, _ = a.call.Write(got.data)
		}
		<-next // tells why, where the process did not take the answer
		return nil
	case <-a.conn.Done():
		return a.conn.Err()
	}
}

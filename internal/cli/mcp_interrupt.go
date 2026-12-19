package cli

import (
	"bufio"
	"context"
	"errors"
	"time"
)

// mcpRead is one line, or the error that ended the input.
type mcpRead struct {
	line []byte
	err  error
}

// startMCPReader reads the lines of reader on a goroutine of its own, because a read of stdin takes no
// context and the loop must still end on a signal. The reader hands over one line at a time and reads the
// next only after next was signalled, so the loop may look at the buffered input while it handles a line.
// Closing done releases it; a read that is still blocked ends with the process.
func startMCPReader(reader *bufio.Reader, done <-chan struct{}) (<-chan mcpRead, chan<- struct{}) {
	lines, next := make(chan mcpRead), make(chan struct{})
	go func() {
		for {
			line, err := readMCPLine(reader)
			select {
			case lines <- mcpRead{line, err}:
			case <-done:
				return
			}
			select {
			case <-next:
			case <-done:
				return
			}
		}
	}()
	return lines, next
}

// interrupted ends a server that a signal stopped: it takes nothing more, cancels the calls in flight, and
// waits for them a moment so each of them writes its log entry. The answers are not written.
func (s *mcpServer) interrupted() error {
	s.cancelAll()
	finished := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(finished)
	}()
	timer := time.NewTimer(2 * interruptGrace)
	defer timer.Stop()
	select {
	case <-finished:
	case <-timer.C:
	}
	return s.opts.interruptExit(errors.New("the MCP server was interrupted"))
}

// nextMCPLine waits for the next line of the input, or for ctx to end first.
func nextMCPLine(ctx context.Context, lines <-chan mcpRead) (mcpRead, bool) {
	select {
	case got := <-lines:
		return got, ctx.Err() == nil
	case <-ctx.Done():
		return mcpRead{}, false
	}
}

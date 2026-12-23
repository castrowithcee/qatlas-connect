//go:build linux

package main

import (
	"io"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The terminal dialog that the update tests share.

// dialogStep answers one prompt of a dialog: once marker appears after the last answer, answer is typed;
// for a secret answer only once the terminal no longer echoes.
type dialogStep struct {
	marker, answer string
	secret         bool
}

// runDialog runs the binary with a pseudo-terminal as its controlling terminal, standard output, and
// standard error, and stdin as its standard input, and answers its prompts in turn. It returns everything
// written to the terminal and the exit code.
func runDialog(t *testing.T, c *runner, stdin string, steps []dialogStep, args ...string) (string, int) {
	t.Helper()
	master, slave := openPTY(t)
	defer master.Close()
	cmd := exec.Command(c.bin, args...)
	cmd.Env = c.environ(t)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Stdout, cmd.Stderr = slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 1}
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting %v: %v", args, err)
	}
	_ = slave.Close()
	var mu sync.Mutex
	var out strings.Builder
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			mu.Lock()
			out.Write(buf[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	text := func() string { mu.Lock(); defer mu.Unlock(); return out.String() }
	from := 0
	for _, step := range steps {
		for deadline := time.Now().Add(60 * time.Second); ; {
			now := text()
			if i := strings.Index(now[from:], step.marker); i >= 0 &&
				(!step.secret || echoOff(master)) {
				from += i + len(step.marker)
				break
			}
			if time.Now().After(deadline) {
				_ = cmd.Process.Kill()
				t.Fatalf("%v: no %q appeared: %q", args, step.marker, now)
			}
			time.Sleep(10 * time.Millisecond)
		}
		if _, err := io.WriteString(master, step.answer+"\n"); err != nil {
			t.Fatalf("typing at the terminal: %v", err)
		}
	}
	err := cmd.Wait()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("running %v: %v", args, err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
	c.seen.WriteString(text())
	return text(), code
}

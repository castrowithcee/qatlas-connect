//go:build linux || darwin

package cli

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/ptytest"
)

// At a real terminal a change without any option asks exactly one question, and only yes to it takes effect.
func TestAChangeAsksOnceAtARealTerminal(t *testing.T) {
	file := exportAll(t, transferSource(t))
	for answer, imported := range map[string]bool{"y": true, "n": false, "": false} {
		target := transferTarget(t)
		terminal, err := ptytest.Start(ptytest.Command{
			Path: os.Args[0], Args: []string{"config", "import", file, "--config", configIn(target)},
			Env: []string{runAsQatlasEnv + "=1", "HOME=" + target, "QCONNECT_HOME=" + target, "TMPDIR=" + t.TempDir(),
				"DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent"},
		})
		if err != nil {
			t.Fatal(err)
		}
		defer terminal.Close()
		if err := terminal.WaitForText(30*time.Second, "[y/N]"); err != nil {
			t.Fatalf("no question: %v\n%s", err, terminal.Output())
		}
		if _, err := terminal.Write([]byte(answer + "\r")); err != nil {
			t.Fatal(err)
		}
		code, err := terminal.Wait(30 * time.Second)
		out := terminal.Output()
		if err != nil || code != exitOK || strings.Count(out, "[y/N]") != 1 {
			t.Errorf("answer %q: exit %d, %v:\n%s", answer, code, err, out)
		}
		if _, err := os.Stat(configIn(target)); (err == nil) != imported {
			t.Errorf("answer %q: configuration written %v, want %v", answer, err == nil, imported)
		}
	}
}

package cli

import (
	"context"
	"fmt"
	"html"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/web"
)

// launchBrowser opens the coupling URL of server through a private file, so that no process argument
// carries the token. The file is removed once a browser is coupled, the token expired, or ctx ended;
// remove does it at once, is never nil, and may be called repeatedly. A nil open selects the platform
// default.
func launchBrowser(ctx context.Context, server *web.Server, open func(string) error) (remove func(), err error) {
	if open == nil {
		open = openBrowser
	}
	dir, err := launchDir()
	if err != nil {
		return func() {}, err
	}
	path, err := writeLaunchFile(dir, server.URL())
	if err != nil {
		return func() {}, err
	}
	remove = sync.OnceFunc(func() { _ = os.Remove(path) })
	if err := open(path); err != nil {
		remove()
		return remove, err
	}
	go func() {
		expired := time.NewTimer(web.TokenTTL)
		defer expired.Stop()
		select {
		case <-server.Coupled():
		case <-expired.C:
		case <-ctx.Done():
		}
		remove()
	}()
	return remove, nil
}

// stopContext returns a context the first of stopSignals ends. A second interrupt then ends the program at once,
// also while a save is still waited for. A second hang-up does not: a closing terminal can send two.
func stopContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := signal.NotifyContext(parent, stopSignals()...)
	context.AfterFunc(ctx, func() { signal.Reset(os.Interrupt, syscall.SIGTERM) })
	return ctx, cancel
}

// stopSignals returns what ends a run. A closed terminal is among them, so that it still removes the launch
// file, unless the run was started to survive one.
func stopSignals() []os.Signal {
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) {
		signals = append(signals, syscall.SIGHUP)
	}
	return signals
}

// launchDir returns a directory the browser can read. A browser packaged as a snap sees neither /tmp nor
// hidden directories, which leaves the home directory itself.
func launchDir() (string, error) {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return os.TempDir(), nil
	}
	return os.UserHomeDir()
}

// writeLaunchFile writes a page that leads to url. CreateTemp gives it mode 0600 and an unused name.
func writeLaunchFile(dir, url string) (string, error) {
	f, err := os.CreateTemp(dir, "qconnect-web-*.html")
	if err != nil {
		return "", err
	}
	target := html.EscapeString(url)
	_, err = fmt.Fprintf(f, `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>qconnect</title>
<meta http-equiv="refresh" content="0;url=%s"></head>
<body><p><a href="%s">Open qconnect</a></p></body></html>
`, target, target)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return filepath.Abs(f.Name())
}

// openBrowser starts the platform's default way of opening a local file, without waiting for it and
// without letting its output reach this process's own streams. It is a best-effort convenience: a nil
// return means the platform opener was started, not that a browser actually showed the page, and any
// failure simply leaves the printed URL as the way to continue.
func openBrowser(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// Reap the opener in the background once it exits, so it never lingers as a zombie process.
	go func() { _ = cmd.Wait() }()
	return nil
}

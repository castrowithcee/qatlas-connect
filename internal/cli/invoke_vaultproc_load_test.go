//go:build linux || darwin || windows

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	loadTool = "echo.load.get"
	// loadedAnswer is the largest answer the tool reads, and loadedResult what it makes of it at most: the bounds
	// of the shipped tool with the largest answer.
	loadedAnswer = 64 << 20
	loadedResult = 8 << 20
)

// load is a number of equal calls that run at once.
type load struct {
	calls int
	// answer is the size of an answer, content that of the text a call sends, upload that of a file it reads as a
	// whole and sends in a form.
	answer, content, upload int64
	// stall is how long the service is silent in the middle of an answer.
	stall time.Duration
	// http2 has all calls share a connection.
	http2 bool
	// generic has the tool decode an answer without a type of its own, which takes several times the memory.
	generic bool
	// whole has the tool return all it read instead of the first loadedResult bytes.
	whole bool
}

// loadRow is one row of an answer, in the shape of a report.
type loadRow struct {
	Dimensions []loadValue `json:"dimensionValues"`
	Metrics    []loadValue `json:"metricValues"`
}

type loadValue struct {
	Value string `json:"value"`
}

const sentRow = `{"dimensionValues":[{"value":"/blog/2026/a-page-with-a-title"},{"value":"20261224"},{"value":"Germany"}],` +
	`"metricValues":[{"value":"1234"},{"value":"56"}]}`

func registerLoadTool(registry *capability.Registry) error {
	return registry.Register("echo", capability.Operation{Handler: askLoad, Descriptor: capability.Descriptor{
		ID: loadTool, Version: 1, Description: "Echo", Provider: "echo",
		Risk: capability.Risk{Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
			Confirmation: capability.ConfirmationNone, DataSensitivity: "test"},
		InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`)}})
}

func askLoad(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, _ *redact.Redactor,
	arguments json.RawMessage) (any, error) {
	value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, "token")
	if err != nil {
		return nil, err
	}
	var args struct {
		Query   string `json:"query"`
		Content string `json:"content"`
		Upload  int64  `json:"upload"`
		Generic bool   `json:"generic"`
		Whole   bool   `json:"whole"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return nil, err
	}
	file, err := provider.ReadUpload(ctx, io.LimitReader(zeros{}, args.Upload))
	if err != nil {
		return nil, err
	}
	body := bytes.Join([][]byte{[]byte(args.Content), file}, []byte("\n"))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, resolved.BaseURL+"?"+args.Query, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	resp, err := provider.NoRedirectClient(time.Minute, nil, provider.TrustOf(value)).Do(req)
	if err != nil {
		return nil, provider.Transport("ask", "Echo", err)
	}
	defer resp.Body.Close()
	shown := loadedResult / len(sentRow)
	if args.Whole {
		shown = loadedAnswer
	}
	if args.Generic {
		var answer map[string]any
		if failed := provider.ReadJSON("ask", "Echo", resp.Body, loadedAnswer, &answer); failed != nil {
			return nil, failed
		}
		rows, _ := answer["rows"].([]any)
		return map[string]any{"rows": rows[:min(len(rows), shown)]}, nil
	}
	var answer struct {
		Rows []loadRow `json:"rows"`
	}
	if failed := provider.ReadJSON("ask", "Echo", resp.Body, loadedAnswer, &answer); failed != nil {
		return nil, failed
	}
	return map[string]any{"rows": answer.Rows[:min(len(answer.Rows), shown)]}, nil
}

// loadProcess is a vault process of its own with the load tool, and the service of that tool.
type loadProcess struct {
	path   string
	client *vaultproc.Client
	pid    int
}

func newLoadProcess(t *testing.T, http2 bool) *loadProcess {
	t.Helper()
	for name, value := range map[string]string{"QCONNECT_CONFIG": "", "QCONNECT_HOME": "", invokeInVaultEnv: "1", heldToolsEnv: "1"} {
		t.Setenv(name, value)
	}
	service := &heldService{Server: httptest.NewUnstartedServer(http.HandlerFunc(serveLoad))}
	service.EnableHTTP2 = http2
	service.StartTLS()
	t.Cleanup(service.Close)
	p := &loadProcess{path: writeConfig(t, service.config())}
	dir := filepath.Dir(p.path)
	v := seedEncryptedVault(t, dir, "kept", "token", canaryVault, "s3cret-phrase")
	approveFixture(t, v, heldRegistry(), p.path)
	p.client = withVaultProcess(t, dir)
	invokeInVaultProcess = true
	t.Cleanup(func() { invokeInVaultProcess = false })
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	if code, stdout, stderr := runRegistry(t, heldRegistry(), "vault", "unlock", "--config", p.path); code != exitOK {
		t.Fatalf("unlock: exit %d, %q, %q", code, stdout, stderr)
	}
	status, err := p.client.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p.pid = status.PID
	return p
}

// serveLoad answers rows of size bytes, and is silent for stall milliseconds in the middle.
func serveLoad(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	size, _ := strconv.Atoi(r.FormValue("size"))
	stall, _ := strconv.Atoi(r.FormValue("stall"))
	rows := []byte(strings.Repeat(sentRow+",", 32<<10/len(sentRow)))
	_, _ = io.WriteString(w, `{"rows":[`)
	for sent := 0; sent < size; sent += len(rows) {
		if stall > 0 && sent >= size/2 {
			_ = http.NewResponseController(w).Flush()
			select {
			case <-time.After(time.Duration(stall) * time.Millisecond):
			case <-r.Context().Done():
				return
			}
			stall = 0
		}
		if _, err := w.Write(rows); err != nil {
			return
		}
	}
	_, _ = io.WriteString(w, sentRow+"]}")
}

// call runs one call of l and returns how it ended.
func (p *loadProcess) call(ctx context.Context, l load) error {
	opts := &Options{Config: p.path, Redactor: &redact.Redactor{}}
	core, err := applicationCoreForInvoke(opts, heldRegistry(), "cli", nil)
	if err != nil {
		return err
	}
	arguments, err := json.Marshal(map[string]any{"content": strings.Repeat("x", int(l.content)), "generic": l.generic, "whole": l.whole,
		"upload": l.upload,
		"query":  fmt.Sprintf("size=%d&stall=%d", l.answer, l.stall.Milliseconds())})
	if err != nil {
		return err
	}
	response, err := core.Invoke(ctx, application.InvokeRequest{Operation: loadTool, Connection: "held", Arguments: arguments})
	if err != nil {
		return endedCall(context.Background(), ctx, invokeTimeout, err, heldRegistry(), loadTool)
	}
	if want := min(l.answer, loadedResult) * 9 / 10; int64(len(response.Result)) < want {
		return fmt.Errorf("the result has %d bytes, want at least %d", len(response.Result), want)
	}
	return nil
}

// run runs all loads at once, each call with the time of an invoke, and returns how the calls ended.
func (p *loadProcess) run(loads ...load) (succeeded int, failed []error) {
	ctx, cancel := context.WithTimeout(context.Background(), invokeTimeout)
	defer cancel()
	var mu sync.Mutex
	var calls sync.WaitGroup
	for _, l := range loads {
		for range l.calls {
			calls.Go(func() {
				err := p.call(ctx, l)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					failed = append(failed, err)
				} else {
					succeeded++
				}
			})
		}
	}
	calls.Wait()
	return succeeded, failed
}

// isTimeout reports whether err says that the time of a call was over.
func isTimeout(err error) bool {
	var failure *provider.Error
	return errors.As(err, new(*deadlineError)) || errors.As(err, &failure) && failure.Class == provider.ClassTimeout
}

// memoryOf returns the present and the largest resident memory of the process pid in MiB, or false where the
// platform tells neither.
func memoryOf(pid int) (now, peak int, ok bool) {
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, 0, false
	}
	for line := range strings.Lines(string(status)) {
		name, value, _ := strings.Cut(strings.TrimSuffix(strings.TrimSpace(line), " kB"), ":")
		kib, _ := strconv.Atoi(strings.TrimSpace(value))
		switch name {
		case "VmRSS":
			now = kib >> 10
		case "VmHWM":
			peak = kib >> 10
		}
	}
	return now, peak, peak > 0
}

// Under more large answers than the process has memory for, every call ends with success or with a timeout, and the
// process stays within its limit.
func TestCallsUnderLoadStayWithinTheMemoryLimit(t *testing.T) {
	p := newLoadProcess(t, false)
	loads := []load{{calls: 1, answer: 63 << 20}, {calls: 15, answer: 2 << 20}, {calls: 16, answer: 2 << 20, generic: true}}
	succeeded, failed := p.run(loads...)
	for _, err := range failed {
		if !isTimeout(err) {
			t.Errorf("a call ended with %v, want success or a timeout", err)
		}
	}
	if succeeded == 0 {
		t.Error("no call succeeded")
	}
	if status, err := p.client.Status(context.Background()); err != nil || status.PID != p.pid {
		t.Errorf("Status() = %+v, %v, want the same process still running", status, err)
	}
	if _, peak, ok := memoryOf(p.pid); ok && peak > vaultproc.MemoryLimit>>20 {
		t.Errorf("the process took %d MiB, want at most %d", peak, vaultproc.MemoryLimit>>20)
	} else {
		t.Logf("%d calls succeeded, %d timed out, the process took %d MiB", succeeded, len(failed), peak)
	}
}

// loadEnv lists the loads TestMeasureVaultProcessMemory runs, by name and separated by commas, or all.
const loadEnv = "QATLAS_MEASURE_LOADS"

var measuredLoads = map[string][]load{
	"one-largest":     {{calls: 1, answer: 63 << 20}},
	"four-largest":    {{calls: 4, answer: 63 << 20}},
	"many-small":      {{calls: 32, answer: 1 << 20}},
	"many-7MB":        {{calls: 16, answer: 7 << 20}},
	"many-medium":     {{calls: 32, answer: 7 << 20}},
	"many-http2":      {{calls: 32, answer: 7 << 20, http2: true}},
	"generic-small":   {{calls: 32, answer: 1 << 20, generic: true}},
	"generic-medium":  {{calls: 32, answer: 4 << 20, generic: true}},
	"generic-large":   {{calls: 1, answer: 16 << 20, generic: true}},
	"generic-32MB":    {{calls: 1, answer: 32 << 20, generic: true}},
	"whole-16MB":      {{calls: 1, answer: 15 << 20, whole: true}},
	"whole-generic":   {{calls: 1, answer: 15 << 20, whole: true, generic: true}},
	"eight-generic":   {{calls: 8, answer: 15 << 20, whole: true, generic: true}},
	"generic-mixed":   {{calls: 28, answer: 4 << 20, generic: true}, {calls: 4, answer: 8 << 20, generic: true}},
	"mixed":           {{calls: 28, answer: 4 << 20}, {calls: 4, answer: 63 << 20}},
	"twice-the-slots": {{calls: 64, answer: 2 << 20}},
	"large-arguments": {{calls: 32, answer: 1 << 10, content: 7 << 20}},
	"uploads":         {{calls: 32, answer: 1 << 10, upload: 5 << 20}},
	"large-uploads":   {{calls: 8, answer: 1 << 10, upload: 50 << 20}},
	"stalled":         {{calls: 28, answer: 16 << 20, stall: 5 * time.Second}, {calls: 4, answer: 4 << 20}},
	"stalled-largest": {{calls: 32, answer: 63 << 20, stall: 5 * time.Second}},
}

// TestMeasureVaultProcessMemory prints what a vault process holds under loads of all kinds. It takes minutes and
// checks nothing, so it runs only where loadEnv asks for it.
func TestMeasureVaultProcessMemory(t *testing.T) {
	asked := os.Getenv(loadEnv)
	if asked == "" {
		t.Skip(loadEnv + " names no load")
	}
	for name, loads := range measuredLoads {
		if asked != "all" && !strings.Contains(","+asked+",", ","+name+",") {
			continue
		}
		t.Run(name, func(t *testing.T) {
			p := newLoadProcess(t, loads[0].http2)
			idle, _, ok := memoryOf(p.pid)
			if !ok {
				t.Skip("this platform does not tell the memory of a process")
			}
			start := time.Now()
			succeeded, failed := p.run(loads...)
			took := time.Since(start)
			_, peak, _ := memoryOf(p.pid)
			time.Sleep(3 * time.Second)
			after, _, _ := memoryOf(p.pid)
			t.Logf("| %s | %d | %d | %.1f s | %d | %d | %d |", name, succeeded, len(failed), took.Seconds(), idle, peak, after)
			for _, err := range failed {
				if !isTimeout(err) {
					t.Errorf("a call ended with %v, want success or a timeout", err)
				}
			}
			if len(failed) > 0 {
				t.Logf("failed as %v", failed[0])
			}
		})
	}
}

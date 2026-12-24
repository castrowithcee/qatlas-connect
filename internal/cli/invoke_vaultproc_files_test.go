//go:build linux || darwin || windows

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	fileDownload = "echo.file.download"
	fileUpload   = "echo.file.upload"
)

func registerFileTools(registry *capability.Registry) error {
	for id, tool := range map[string]struct {
		direction config.LocalFiles
		handler   capability.Handler
	}{fileDownload: {config.LocalFilesWrite, downloadFile}, fileUpload: {config.LocalFilesRead, uploadFiles}} {
		err := registry.Register("echo", capability.Operation{Handler: tool.handler, Descriptor: capability.Descriptor{
			ID: id, Version: 1, Description: "Echo", Provider: "echo", LocalFiles: tool.direction,
			Risk: capability.Risk{Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
				Confirmation: capability.ConfirmationNone, DataSensitivity: "test"},
			InputSchema: json.RawMessage(`{"type":"object","properties":{"local_path":{"type":"string"},` +
				`"second_path":{"type":"string"},"query":{"type":"string"},"then":{"type":"string"}}}`),
			OutputSchema: json.RawMessage(`{"type":"object"}`)}})
		if err != nil {
			return err
		}
	}
	return nil
}

type fileArguments struct {
	LocalPath string `json:"local_path"`
	// SecondPath is a further file to upload.
	SecondPath string `json:"second_path"`
	Query      string `json:"query"`
	// Then is a request a download sends once its file is written.
	Then string `json:"then"`
}

// askFiles sends body to the service of the connection, without its length, so all of it is read before the answer.
func askFiles(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, query string,
	body localfile.UploadFile) (*http.Response, error) {
	value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, "token")
	if err != nil {
		return nil, err
	}
	method, reader := http.MethodGet, io.Reader(nil)
	if body != nil {
		method, reader = http.MethodPost, body
	}
	req, err := http.NewRequestWithContext(ctx, method, resolved.BaseURL+"?"+query, reader)
	if err != nil {
		return nil, err
	}
	resp, err := provider.NoRedirectClient(time.Hour, nil, provider.TrustOf(value)).Do(req)
	if err != nil {
		return nil, provider.Transport("ask", "Echo", err)
	}
	return resp, nil
}

func downloadFile(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, _ *redact.Redactor,
	arguments json.RawMessage) (any, error) {
	var args fileArguments
	if err := json.Unmarshal(arguments, &args); err != nil {
		return nil, err
	}
	download, err := localfile.CreateDownload(ctx, resolved, args.LocalPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = download.Abort() }()
	resp, err := askFiles(ctx, resolved, secrets, args.Query, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if size, err := strconv.ParseInt(resp.Header.Get("X-Announced-Size"), 10, 64); err == nil {
		if err := download.ExpectSize(size); err != nil {
			return nil, err
		}
	}
	if _, err := download.ReadFrom(resp.Body); err != nil {
		return nil, err
	}
	if err := download.Commit(); err != nil {
		return nil, err
	}
	if args.Then != "" {
		then, err := askFiles(ctx, resolved, secrets, args.Then, nil)
		if err != nil {
			return nil, err
		}
		defer then.Body.Close()
		if _, err := io.Copy(io.Discard, then.Body); err != nil {
			return nil, provider.Transport("ask", "Echo", err)
		}
	}
	sum, _ := download.SHA256()
	return map[string]any{"size": download.Size(), "sha256": sum}, nil
}

// uploadFiles opens all its files before it sends the first one, as a tool that sends an album does.
func uploadFiles(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, _ *redact.Redactor,
	arguments json.RawMessage) (any, error) {
	var args fileArguments
	if err := json.Unmarshal(arguments, &args); err != nil {
		return nil, err
	}
	var uploads []localfile.UploadFile
	for _, path := range []string{args.LocalPath, args.SecondPath} {
		if path == "" {
			continue
		}
		upload, err := localfile.OpenUpload(ctx, resolved, path)
		if err != nil {
			return nil, err
		}
		defer upload.Close()
		uploads = append(uploads, upload)
	}
	sent := map[string]any{}
	for _, upload := range uploads {
		resp, err := askFiles(ctx, resolved, secrets, args.Query, upload)
		if err != nil {
			return nil, err
		}
		got, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return nil, provider.InvalidResponse("ask", "Echo sent no answer")
		}
		sum, _ := upload.SHA256()
		sent[upload.FileName()] = map[string]any{"size": upload.FileSize(), "sha256": sum, "received": string(got)}
	}
	return sent, nil
}

// fileService is the service of the file tools. A download has the size the request asks for; "hold" makes it wait in
// the middle until open is closed, and "announce" names another size. For an upload it answers how much arrived, once
// it ran during, where a test sets it.
type fileService struct {
	*heldService
	during atomic.Value // func()
}

func newFileService(t *testing.T) *fileService {
	t.Helper()
	s := &fileService{heldService: &heldService{reached: make(chan struct{}, 64), open: make(chan struct{})}}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

func (s *fileService) serve(w http.ResponseWriter, r *http.Request) {
	s.requests.Add(1)
	if r.Method == http.MethodPost {
		first, _ := io.CopyN(io.Discard, r.Body, 1)
		if during, ok := s.during.Load().(func()); ok {
			during()
		}
		rest, _ := io.Copy(io.Discard, r.Body)
		_, _ = fmt.Fprint(w, first+rest)
		return
	}
	size, _ := strconv.ParseInt(r.FormValue("size"), 10, 64)
	if announced := r.FormValue("announce"); announced != "" {
		w.Header().Set("X-Announced-Size", announced)
	}
	_, _ = io.CopyN(w, zeros{}, size/2)
	if r.FormValue("hold") != "" {
		_ = http.NewResponseController(w).Flush()
		s.reached <- struct{}{}
		select {
		case <-s.open:
		case <-r.Context().Done():
			return
		}
	}
	_, _ = io.CopyN(w, zeros{}, size-size/2)
}

// releasing is the configuration of the service with dir released in both directions.
func (s *fileService) releasing(dir string) string {
	quoted, _ := json.Marshal([]string{dir})
	return strings.Replace(s.config(), "effects: [read, update]",
		fmt.Sprintf("effects: [read, update], files: {read: %s, write: %s}", quoted, quoted), 1)
}

// newFileFixture is an echoFixture with the file tools and their service, whose connection releases dir.
func newFileFixture(t *testing.T) (f *echoFixture, service *fileService, dir string) {
	t.Helper()
	service, dir = newFileService(t), t.TempDir()
	f = newEchoFixtureOf(t, service.releasing(dir))
	if err := registerFileTools(f.registry); err != nil {
		t.Fatal(err)
	}
	return f, service, dir
}

func fileCommand(f *echoFixture, operation string, args ...string) []string {
	command := []string{"invoke", operation, "--connection", "held", "--config", f.path}
	for _, arg := range args {
		if strings.HasPrefix(arg, "--") {
			command = append(command, arg)
		} else {
			command = append(command, "--arg", arg)
		}
	}
	return command
}

// wantOnly checks that dir holds the files want and no temporary one.
func wantOnly(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if strings.Join(names, " ") != strings.Join(want, " ") {
		t.Errorf("the directory holds %v, want %v", names, want)
	}
}

type fileCall struct {
	operation string
	args      []string
	during    func(dir string)
	code      int
	want      string // in the output
}

// fileCalls name the released directory DIR.
var fileCalls = map[string]fileCall{
	"download": {operation: fileDownload, args: []string{"local_path=DIR/new", "query=size=1000000&announce=1000000"},
		want: `"size":1000000`},
	"download that replaces a file": {operation: fileDownload, args: []string{"local_path=DIR/there", "query=size=10", "--confirm"},
		want: `"event":"local-file-replaced"`},
	"download over a file": {operation: fileDownload, args: []string{"local_path=DIR/there", "query=size=10"},
		code: exitUsage, want: "confirmation-required"},
	"download outside": {operation: fileDownload, args: []string{"local_path=DIR-other/new", "query=size=10"}, code: exitUsage,
		want: "is not inside a directory the connection releases"},
	"download through a link out": {operation: fileDownload, args: []string{"local_path=DIR/out/new", "query=size=10"},
		code: exitUsage, want: "releases for this direction"},
	"download too short": {operation: fileDownload, args: []string{"local_path=DIR/new", "query=size=1000000&announce=1000001"},
		code: exitRuntime, want: "is shorter than the reported size"},
	"download too long": {operation: fileDownload, args: []string{"local_path=DIR/new", "query=size=1000000&announce=999999"},
		code: exitRuntime, want: "is longer than the reported size"},
	"upload":             {operation: fileUpload, args: []string{"local_path=DIR/large"}, want: `"received":"3000000"`},
	"upload of an album": {operation: fileUpload, args: []string{"local_path=DIR/large", "second_path=DIR/there"}, want: `"received":"5"`},
	"upload outside": {operation: fileUpload, args: []string{"local_path=DIR/../new"}, code: exitUsage,
		want: "must not contain '..'"},
	"upload through a link out": {operation: fileUpload, args: []string{"local_path=DIR/out/secret"}, code: exitUsage,
		want: "releases for this direction"},
	"upload of an album with a missing file": {operation: fileUpload, args: []string{"local_path=DIR/large", "second_path=DIR/none"},
		code: exitUsage, want: "names no existing file"},
	"upload of a file that grows": {operation: fileUpload, args: []string{"local_path=DIR/large"}, code: exitRuntime,
		during: func(dir string) {
			if file, err := os.OpenFile(filepath.Join(dir, "large"), os.O_APPEND|os.O_WRONLY, 0); err == nil {
				_, _ = file.WriteString("more")
				_ = file.Close()
			}
		}, want: "ask"},
}

// prepareFiles fills the released directory anew.
func prepareFiles(t *testing.T, dir string, linked bool) {
	t.Helper()
	outside := t.TempDir()
	for name, content := range map[string]string{filepath.Join(dir, "there"): "there", filepath.Join(outside, "secret"): "secret",
		filepath.Join(dir, "large"): strings.Repeat("0123456789", 300000)} {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Remove(filepath.Join(dir, "new"))
	_ = os.Remove(filepath.Join(dir, "out"))
	if err := os.Symlink(outside, filepath.Join(dir, "out")); err != nil && linked {
		t.Skip("this system lets the test create no symbolic link")
	}
}

// Tools with local files run in the vault process, and end as they do in a command that unlocked the vault itself: with
// the same output, codes and files.
func TestLocalFilesOfCallsInTheVaultProcess(t *testing.T) {
	f, service, dir := newFileFixture(t)
	unlocked, err := secret.New(filepath.Dir(f.path), &redact.Redactor{})
	if err != nil {
		t.Fatal(err)
	}
	unlocked = unlocked.WithVault(f.vault, nil)
	for name, call := range fileCalls {
		t.Run(name, func(t *testing.T) {
			var outputs, left [2]string
			for i, there := range []bool{true, false} {
				prepareFiles(t, dir, strings.Contains(name, "link"))
				service.during.Store(func() {
					if call.during != nil {
						call.during(dir)
					}
				})
				opts := &Options{Redactor: &redact.Redactor{}}
				if !there {
					opts.Secrets = unlocked
				}
				ran := vaultCalls.Load()
				args := make([]string, len(call.args))
				for j, arg := range call.args {
					args[j] = strings.ReplaceAll(arg, "DIR", dir)
				}
				code, stdout, stderr := runOptions(t, f.registry, opts, fileCommand(f, call.operation, args...)...)
				if code != call.code || !strings.Contains(stdout+stderr, call.want) {
					t.Errorf("in the vault process = %t: exit %d, %q, %q, want exit %d with %q", there, code, stdout, stderr, call.code, call.want)
				}
				if inVault := vaultCalls.Load() == ran+1; inVault != there {
					t.Errorf("in the vault process = %t, want %t", inVault, there)
				}
				if strings.Contains(stderr, "local-file-replaced") {
					stderr = strconv.Itoa(strings.Count(stderr, "\n")) // the event holds a time and an id
				}
				outputs[i], left[i] = fmt.Sprint(code, stdout, stderr), listing(t, dir)
			}
			if outputs[0] != outputs[1] || left[0] != left[1] {
				t.Errorf("in the vault process: %s\nleaving %s\nin the caller: %s\nleaving %s", outputs[0], left[0], outputs[1], left[1])
			}
		})
	}
}

// listing names the files in dir with their sizes.
func listing(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var list strings.Builder
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
			_, _ = fmt.Fprintf(&list, "%s %d, ", entry.Name(), info.Size())
		}
	}
	return list.String()
}

const heldDownload = "query=size=8000000&hold=1"

// awaitHeldDownload waits until the caller of a held download has all that arrives before the service goes on.
func awaitHeldDownload(t *testing.T, service *fileService, dir string) {
	t.Helper()
	service.awaitRequest(t)
	const arrived = 4000000 / localfile.MaxPiece * localfile.MaxPiece
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		parts, _ := filepath.Glob(filepath.Join(dir, "*.part"))
		if len(parts) != 1 {
			continue
		}
		if info, err := os.Stat(parts[0]); err == nil && info.Size() == arrived {
			return
		}
	}
	t.Fatalf("no temporary file with %d bytes after 30 s", arrived)
}

// A download that a signal, a lock or its time limit ends in the middle leaves no file, and no temporary one either.
func TestAnEndedDownloadLeavesNoFile(t *testing.T) {
	interrupt := &interruptFeed{}
	for name, test := range map[string]struct {
		end  func(t *testing.T, f *echoFixture)
		code int
		want string
	}{
		"interrupt": {func(*testing.T, *echoFixture) { interrupt.fire() }, exitInterrupted, "the call was interrupted"},
		"lock": {func(t *testing.T, f *echoFixture) {
			if code, _, stderr := runRegistry(t, f.registry, "vault", "lock", "--config", f.path); code != exitOK {
				t.Errorf("lock: exit %d, %q", code, stderr)
			}
		}, exitRuntime, "vault-locked"},
		"time limit": {func(*testing.T, *echoFixture) {}, exitRuntime, "timeout"},
	} {
		t.Run(name, func(t *testing.T) {
			f, service, dir := newFileFixture(t)
			opts := &Options{Redactor: &redact.Redactor{}}
			switch name {
			case "interrupt":
				opts.interrupt = interrupt.context
			case "time limit":
				original := invokeTimeout
				invokeTimeout = 3 * time.Second
				defer func() { invokeTimeout = original }()
			}
			ended := f.start(t, opts, fileCommand(f, fileDownload, "local_path="+filepath.Join(dir, "new"), heldDownload)...)
			awaitHeldDownload(t, service, dir)
			test.end(t, f)
			if ran := awaitCommand(t, ended); ran.code != test.code || !strings.Contains(ran.stderr, test.want) {
				t.Errorf("%+v, want exit %d with %q", ran, test.code, test.want)
			}
			entriesAfter(t, f.vault, 1, 0)
			wantOnly(t, dir)
		})
	}
}

// A file that was written before a lock took the result of its call is not passed over: the caller says so, and reports
// the file it replaced.
func TestALockAfterADownloadTellsThatTheFileIsThere(t *testing.T) {
	f, service, dir := newFileFixture(t)
	path := filepath.Join(dir, "there")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	ended := f.start(t, &Options{Redactor: &redact.Redactor{}},
		fileCommand(f, fileDownload, "local_path="+path, "query=size=10", "then=size=10&hold=1", "--confirm")...)
	service.awaitRequest(t)
	if err := f.client.Lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	ran := awaitCommand(t, ended)
	if ran.code != exitRuntime || !strings.Contains(ran.stderr, "the local file was written, but the vault process ended or was locked") ||
		strings.Count(ran.stderr, `"event":"local-file-replaced"`) != 1 {
		t.Errorf("%+v, want the file told as written and replaced", ran)
	}
	if got := listing(t, dir); got != "there 10, " {
		t.Errorf("the directory holds %s", got)
	}
}

// A lock while pieces of a file are under way leaves no file either. What the caller learns then depends on whether the
// connection was cut within a piece.
func TestALockWhileAFileArrivesLeavesNoFile(t *testing.T) {
	f, service, dir := newFileFixture(t)
	ended := f.start(t, &Options{Redactor: &redact.Redactor{}},
		fileCommand(f, fileDownload, "local_path="+filepath.Join(dir, "new"), "query=size=100000000000")...)
	for service.requests.Load() == 0 || listing(t, dir) == "" {
		time.Sleep(time.Millisecond)
	}
	if err := f.client.Lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	ran := awaitCommand(t, ended)
	if ran.code != exitRuntime || !strings.Contains(ran.stderr, "vault-locked") && !strings.Contains(ran.stderr, "the vault process ended") {
		t.Errorf("%+v, want the end by the lock", ran)
	}
	wantOnly(t, dir)
}

// The end of the vault process in the middle of a download leaves no file, and its caller says what happened.
func TestADownloadWhoseVaultProcessIsKilledLeavesNoFile(t *testing.T) {
	service, dir := newFileService(t), t.TempDir()
	p := newProcessesFor(t, service.heldService, service.releasing(dir))
	status, err := p.client.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_, ended := p.call(t, fileDownload, "--arg", "local_path="+filepath.Join(dir, "new"), "--arg", heldDownload)
	service.reached <- struct{}{} // call took the request
	awaitHeldDownload(t, service, dir)
	killProcess(status.PID)
	if ran := awaitCommand(t, ended); ran.code != exitRuntime || !strings.Contains(ran.stderr, "the vault process ended during the call") {
		t.Errorf("%+v, want the end of the vault process", ran)
	}
	wantOnly(t, dir)
}

// countingOpener takes downloads without a disk and notes the largest heap of this process meanwhile.
type countingOpener struct {
	localfile.InProcess
	size, heap atomic.Int64
}

type countingFile struct {
	localfile.DownloadFile
	opener *countingOpener
	pieces int
}

func (o *countingOpener) CreateDownload(context.Context, *config.Resolved, string) (localfile.DownloadFile, error) {
	return &countingFile{opener: o}, nil
}

func (f *countingFile) Write(p []byte) (int, error) {
	if f.pieces++; f.pieces%200 == 0 {
		var stats runtime.MemStats
		runtime.GC() // what is no longer in use says more of the tests before than of this file
		runtime.ReadMemStats(&stats)
		f.opener.heap.Store(max(f.opener.heap.Load(), int64(stats.HeapAlloc)))
	}
	f.opener.size.Add(int64(len(p)))
	return len(p), nil
}
func (f *countingFile) SHA256() (string, bool) { return strings.Repeat("0", 64), true }
func (f *countingFile) Commit() error          { return nil }
func (f *countingFile) Abort() error           { return nil }

// The memory of neither process grows with the size of a file: a download of 1 GiB passes through both in pieces.
func TestALargeDownloadPassesInPieces(t *testing.T) {
	const size, allowed = 1 << 30, 128
	service, dir := newFileService(t), t.TempDir()
	p := newProcessesFor(t, service.heldService, service.releasing(dir))
	core, err := applicationCoreForInvoke(&Options{Config: p.path, Redactor: &redact.Redactor{}}, heldRegistry(), "cli", nil)
	if err != nil {
		t.Fatal(err)
	}
	status, err := p.client.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	before, _, _ := memoryOf(status.PID)
	var stats runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&stats)
	arguments, _ := json.Marshal(fileArguments{LocalPath: filepath.Join(dir, "new"), Query: fmt.Sprintf("size=%d", size)})
	opener, start := &countingOpener{}, time.Now()
	ctx, cancel := context.WithTimeout(localfile.WithOpener(context.Background(), opener), 5*time.Minute)
	defer cancel()
	_, err = core.Invoke(ctx, application.InvokeRequest{Operation: fileDownload, Connection: "held", Arguments: arguments})
	if err != nil || opener.size.Load() != size {
		t.Fatalf("Invoke() = %v after %d bytes, want %d", err, opener.size.Load(), size)
	}
	_, peak, _ := memoryOf(status.PID)
	grown := (opener.heap.Load() - int64(stats.HeapAlloc)) >> 20
	t.Logf("%s, the vault process grew from %d to %d MiB, the caller by %d MiB", time.Since(start), before, peak, grown)
	if peak > before+allowed || grown > allowed {
		t.Errorf("the vault process grew from %d to %d MiB, the caller by %d MiB, want at most %d", before, peak, grown, allowed)
	}
}

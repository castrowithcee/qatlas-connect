package localfile_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/localfile/localfiletest"
	"github.com/castrowithcee/qatlas-connect/internal/membudget"
)

// newRelease returns a connection that releases a fresh directory in both directions, and that directory.
func newRelease(t *testing.T) (*config.Resolved, string) {
	t.Helper()
	dir := t.TempDir()
	return &config.Resolved{Files: config.Files{Read: []string{dir}, Write: []string{dir}}}, dir
}

func write(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

// wantFiles checks the names in dir, so no temporary file is left.
func wantFiles(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	if !reflect.DeepEqual(got, append([]string{}, want...)) {
		t.Errorf("the directory holds %v, want %v", got, want)
	}
}

// Files of every size around that of a piece arrive whole in both directions, with size and checksum.
func TestRemoteFilesArriveWhole(t *testing.T) {
	resolved, dir := newRelease(t)
	for _, size := range []int{0, 1, 15, 16, localfile.MaxPiece - 1, localfile.MaxPiece, localfile.MaxPiece + 1, 3*localfile.MaxPiece + 7} {
		content := bytes.Repeat([]byte("0123456789abcdef!"), size/17+1)[:size]
		write(t, filepath.Join(dir, "in.bin"), content)
		target := filepath.Join(dir, fmt.Sprintf("out-%d.bin", size))
		if err := copyRemote(resolved, filepath.Join(dir, "in.bin"), target, int64(size)); err != nil {
			t.Errorf("%d bytes: %v", size, err)
		}
		if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, content) {
			t.Errorf("%d bytes: the file holds %d bytes, %v", size, len(got), err)
		}
	}
}

// copyRemote copies the file from, which has size bytes, to a new file to, both opened in another process.
func copyRemote(resolved *config.Resolved, from, to string, size int64) error {
	up, err := localfiletest.Apart{}.OpenUpload(context.Background(), resolved, from)
	if err != nil {
		return err
	}
	if _, done := up.SHA256(); done || up.FileSize() != size || up.FileName() != filepath.Base(from) {
		return fmt.Errorf("opened as %q with %d bytes, read = %t", up.FileName(), up.FileSize(), done)
	}
	down, err := localfiletest.Apart{}.CreateDownload(context.Background(), resolved, to)
	if err != nil {
		return err
	}
	if err := down.ExpectSize(size); err != nil {
		return err
	}
	if n, err := down.ReadFrom(iotest.HalfReader(up)); err != nil || n != size || down.Size() != n {
		return fmt.Errorf("ReadFrom() = %d, %v", n, err)
	}
	sum, _ := up.SHA256()
	if err := errors.Join(up.Close(), up.Close(), down.ExpectSHA256(sum), down.Commit(), down.Abort()); err != nil {
		return err
	}
	if written, ok := down.SHA256(); !ok || written != sum {
		return fmt.Errorf("SHA256() = %q, %t, want %q", written, ok, sum)
	}
	return nil
}

// fileCase uses files through opener and returns the first error.
type fileCase func(ctx context.Context, opener localfile.Opener, resolved *config.Resolved, dir string) error

func uploadCase(path string, part *localfile.Range, change func(name string) error) fileCase {
	return func(ctx context.Context, opener localfile.Opener, resolved *config.Resolved, dir string) error {
		var up localfile.UploadFile
		var err error
		name := strings.Replace(path, "DIR", dir, 1)
		if part == nil {
			up, err = opener.OpenUpload(ctx, resolved, name)
		} else {
			up, err = opener.OpenUploadRange(ctx, resolved, name, *part, 4)
		}
		if err != nil {
			return err
		}
		if change != nil {
			if err := change(name); err != nil {
				return err
			}
		}
		_, err = io.Copy(io.Discard, up)
		return errors.Join(err, up.Close())
	}
}

func downloadCase(path string, use func(down localfile.DownloadFile) error) fileCase {
	return func(ctx context.Context, opener localfile.Opener, resolved *config.Resolved, dir string) error {
		down, err := opener.CreateDownload(ctx, resolved, strings.Replace(path, "DIR", dir, 1))
		if err != nil {
			return err
		}
		err = use(down)
		if abortErr := down.Abort(); err == nil {
			err = abortErr
		}
		return err
	}
}

func put(content string, before ...func(down localfile.DownloadFile) error) func(down localfile.DownloadFile) error {
	return func(down localfile.DownloadFile) error {
		for _, f := range before {
			if err := f(down); err != nil {
				return err
			}
		}
		if _, err := down.ReadFrom(strings.NewReader(content)); err != nil {
			return err
		}
		return down.Commit()
	}
}

func expectSize(size int64) func(localfile.DownloadFile) error {
	return func(down localfile.DownloadFile) error { return down.ExpectSize(size) }
}

func expectSum(sum string) func(localfile.DownloadFile) error {
	return func(down localfile.DownloadFile) error { return down.ExpectSHA256(sum) }
}

// ignoring leaves an error for Commit to report, as a caller that overlooks it does.
func ignoring(f func(localfile.DownloadFile) error) func(localfile.DownloadFile) error {
	return func(down localfile.DownloadFile) error { _ = f(down); return nil }
}

var fileCases = map[string]fileCase{
	"upload":                 uploadCase("DIR/file", nil, nil),
	"upload, empty path":     uploadCase("", nil, nil),
	"upload, relative":       uploadCase("file", nil, nil),
	"upload, dots":           uploadCase("DIR/../file", nil, nil),
	"upload, outside":        uploadCase("DIR-other/file", nil, nil),
	"upload, link out":       uploadCase("DIR/out", nil, nil),
	"upload, missing":        uploadCase("DIR/none", nil, nil),
	"upload, directory":      uploadCase("DIR/sub", nil, nil),
	"upload, file grew":      uploadCase("DIR/file", nil, func(name string) error { return os.WriteFile(name, []byte("longer now"), 0o600) }),
	"upload, file shrank":    uploadCase("DIR/file", nil, func(name string) error { return os.Truncate(name, 1) }),
	"range":                  uploadCase("DIR/file", &localfile.Range{Offset: 1, Length: 2}, nil),
	"range, to the end":      uploadCase("DIR/file", &localfile.Range{Offset: 2, Length: localfile.ToEnd}, nil),
	"range, invalid":         uploadCase("DIR/file", &localfile.Range{Offset: -1, Length: 1}, nil),
	"range, beyond":          uploadCase("DIR/file", &localfile.Range{Offset: 9, Length: 1}, nil),
	"range, too long":        uploadCase("DIR/file", &localfile.Range{Length: 5}, nil),
	"range, file grew":       uploadCase("DIR/file", &localfile.Range{Length: 2}, func(name string) error { return os.WriteFile(name, []byte("longer now"), 0o600) }),
	"download":               downloadCase("DIR/new", put("content", expectSize(7))),
	"download, link out":     downloadCase("DIR/out/new", put("content")),
	"download, no directory": downloadCase("DIR/none/new", put("content")),
	"download, directory":    downloadCase("DIR/sub", put("content")),
	"download, file there":   downloadCase("DIR/file", put("content")),
	"download, file appears": downloadCase("DIR/new", put("content", func(down localfile.DownloadFile) error {
		return errors.Join(expectSize(7)(down), os.Mkdir("new", 0o700))
	})),
	"download, too long":      downloadCase("DIR/new", put("content", expectSize(3))),
	"download, too short":     downloadCase("DIR/new", put("content", expectSize(8))),
	"download, negative size": downloadCase("DIR/new", put("content", expectSize(-1))),
	"download, size too late": downloadCase("DIR/new", func(down localfile.DownloadFile) error {
		if _, err := down.Write([]byte("content")); err != nil {
			return err
		}
		return down.ExpectSize(3)
	}),
	"download, no checksum":      downloadCase("DIR/new", put("content", expectSum("none"))),
	"download, other checksum":   downloadCase("DIR/new", put("content", expectSum(strings.Repeat("0", 64)))),
	"download, overlooked error": downloadCase("DIR/new", put("content", ignoring(expectSum("none")))),
	"download, body cut off": downloadCase("DIR/new", func(down localfile.DownloadFile) error {
		_, err := down.ReadFrom(io.MultiReader(strings.NewReader("con"), iotest.ErrReader(io.ErrUnexpectedEOF)))
		return err
	}),
	"download, after its end": downloadCase("DIR/new", func(down localfile.DownloadFile) error {
		_ = down.Abort()
		_, err := down.Write([]byte("x"))
		return errors.Join(err, down.Commit())
	}),
}

// Every failure of a file reaches a call in another process as in the process that opened it: with its type, its
// text and the same files left behind.
func TestRemoteFilesFailAsLocalOnesDo(t *testing.T) {
	for name, use := range fileCases {
		t.Run(name, func(t *testing.T) {
			var results, left []string
			for _, opener := range []localfile.Opener{localfile.InProcess{}, localfiletest.Apart{}} {
				resolved, dir := newRelease(t)
				t.Chdir(dir)
				write(t, filepath.Join(dir, "file"), []byte("file!"))
				if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(t.TempDir(), filepath.Join(dir, "out")); err != nil && strings.Contains(name, "link") {
					t.Skip("this system lets the test create no symbolic link")
				}
				results = append(results, describe(use(context.Background(), opener, resolved, dir)))
				entries, err := os.ReadDir(dir)
				if err != nil {
					t.Fatal(err)
				}
				left = append(left, fmt.Sprint(entries))
			}
			if results[0] != results[1] || left[0] != left[1] {
				t.Errorf("in process: %s, leaving %s\napart:      %s, leaving %s", results[0], left[0], results[1], left[1])
			}
			if fails := strings.Contains(name, ","); fails == (results[0] == "<nil>") && name != "range, to the end" {
				t.Errorf("result = %s, want a failure = %t", results[0], fails)
			}
		})
	}
}

// describe returns the text of err and what the core and the providers recognize in it.
func describe(err error) string {
	if err == nil {
		return "<nil>"
	}
	var pathErr *localfile.PathError
	var rangeErr *localfile.RangeError
	var integrityErr *localfile.IntegrityError
	return fmt.Sprint(err, " path=", errors.As(err, &pathErr), pathErr, " range=", errors.As(err, &rangeErr),
		" integrity=", errors.As(err, &integrityErr), " confirm=", errors.Is(err, localfile.ErrOverwriteNeedsConfirmation),
		" cut=", errors.Is(err, io.ErrUnexpectedEOF))
}

// A file is replaced only with the confirmation of the call, and the process that runs the call reports it, once.
func TestRemoteDownloadReplacesAFileWithConfirmation(t *testing.T) {
	resolved, dir := newRelease(t)
	path := filepath.Join(dir, "file")
	write(t, path, []byte("old"))
	served, ran := 0, 0
	caller := localfile.WithOpener(capability.WithConfirmed(context.Background()), localfile.InProcess{})
	server := localfile.NewServer(capability.WithReplacedReporter(caller, func() { served++ }), resolved, config.LocalFilesWrite)
	ctx := capability.WithReplacedReporter(context.Background(), func() { ran++ })
	down, err := localfile.Remote(localfiletest.AskOf(ctx, server)).CreateDownload(ctx, resolved, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := put("new")(down); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "new" || served != 0 || ran != 1 {
		t.Errorf("the file holds %q, reported %d times by the call and %d by the caller, want once by the call", got, ran, served)
	}
	if written, replaced := server.Finished(); !written || !replaced {
		t.Errorf("Finished() = %t, %t", written, replaced)
	}
	wantFiles(t, dir, "file")
}

// The caller opens nothing its own call may not use, whatever the other process asks for.
func TestServerOpensOnlyTheFilesOfItsCall(t *testing.T) {
	resolved, dir := newRelease(t)
	write(t, filepath.Join(dir, "file"), []byte("content"))
	wider := &config.Resolved{Files: config.Files{Read: []string{dir, filepath.Dir(dir)}, Write: []string{filepath.Dir(dir)}}}
	ctx := localfile.WithOpener(context.Background(), localfile.InProcess{})
	for name, test := range map[string]struct {
		direction config.LocalFiles
		asked     *config.Resolved
	}{
		"a tool without local files": {"", resolved},
		"a tool that writes":         {config.LocalFilesWrite, resolved},
		"further directories":        {config.LocalFilesRead, wider},
	} {
		opener := localfile.Remote(localfiletest.AskOf(ctx, localfile.NewServer(ctx, resolved, test.direction)))
		if up, err := opener.OpenUpload(ctx, test.asked, filepath.Join(dir, "file")); up != nil || err == nil || !strings.Contains(err.Error(), "nothing was opened") {
			t.Errorf("%s: OpenUpload() = %v, %v", name, up, err)
		}
	}
	for name, test := range map[string]struct {
		direction config.LocalFiles
		asked     *config.Resolved
	}{
		"a tool that reads": {config.LocalFilesRead, resolved},
		"another directory": {config.LocalFilesWrite, wider},
	} {
		opener := localfile.Remote(localfiletest.AskOf(ctx, localfile.NewServer(ctx, resolved, test.direction)))
		if down, err := opener.CreateDownload(ctx, test.asked, filepath.Join(dir, "new")); down != nil || err == nil || !strings.Contains(err.Error(), "nothing was opened") {
			t.Errorf("%s: CreateDownload() = %v, %v", name, down, err)
		}
	}
	wantFiles(t, dir, "file")
}

// The end of the call closes and removes what it left open, and nothing can be opened after it.
func TestClosedServerLeavesNoFile(t *testing.T) {
	resolved, dir := newRelease(t)
	ctx := localfile.WithOpener(context.Background(), localfile.InProcess{})
	server := localfile.NewServer(ctx, resolved, config.LocalFilesWrite)
	opener := localfile.Remote(localfiletest.AskOf(ctx, server))
	first, err := opener.CreateDownload(ctx, resolved, filepath.Join(dir, "first"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := opener.CreateDownload(ctx, resolved, filepath.Join(dir, "second"))
	if err != nil {
		t.Fatal(err)
	}
	for _, down := range []localfile.DownloadFile{first, second} {
		if _, err := down.Write([]byte("content")); err != nil {
			t.Fatal(err)
		}
	}
	if err := first.Commit(); err != nil {
		t.Fatal(err)
	}
	server.Close()
	wantFiles(t, dir, "first")
	if err := second.Commit(); err == nil {
		t.Error("Commit() after the end of the call succeeded")
	}
	if down, err := opener.CreateDownload(ctx, resolved, filepath.Join(dir, "third")); down != nil || err == nil {
		t.Errorf("CreateDownload() after the end of the call = %v, %v", down, err)
	}
	wantFiles(t, dir, "first")
}

// A process that no longer waits for the end of a download, because the call was canceled or it is gone, gets no file.
func TestUnawaitedCommitLeavesNoFile(t *testing.T) {
	resolved, dir := newRelease(t)
	ctx := localfile.WithOpener(context.Background(), localfile.InProcess{})
	server := localfile.NewServer(ctx, resolved, config.LocalFilesWrite)
	awaited, cancel := context.WithCancel(ctx)
	down, err := localfile.Remote(localfiletest.AskOf(awaited, server)).CreateDownload(ctx, resolved, filepath.Join(dir, "file"))
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := put("content")(down); !errors.Is(err, context.Canceled) {
		t.Errorf("Commit() = %v, want it canceled", err)
	}
	if written, _ := server.Finished(); written {
		t.Error("the download counts as written")
	}
	wantFiles(t, dir)
}

// Answers of a caller that do not fit what was asked fail the file and are never taken for content.
func TestRemoteTrustsNoAnswer(t *testing.T) {
	open := `{"size":4}`
	for name, answers := range map[string][]string{
		"no JSON":                {"none"},
		"negative size":          {`{"size":-1}`},
		"size over the limit":    {`{"size":99999999999999}`},
		"ends early":             {open, `{"end":true,"sha256":"` + strings.Repeat("0", 64) + `"}`},
		"nothing, without end":   {open, `{}`},
		"more than its size":     {open, "DATA {}", "DATA {}"},
		"no checksum at its end": {`{}`, `{"end":true}`},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		resolved, dir := newRelease(t)
		opener := localfile.Remote(func(_, _, into []byte) ([]byte, int, error) {
			if len(answers) == 0 {
				return []byte(`{}`), 0, nil
			}
			answer, isData := strings.CutPrefix(answers[0], "DATA ")
			answers = answers[1:]
			if isData {
				return []byte(answer), len(into), nil
			}
			return []byte(answer), 0, nil
		})
		up, err := opener.OpenUpload(ctx, resolved, filepath.Join(dir, "file"))
		if err == nil {
			_, err = io.ReadAll(up)
			if _, done := up.SHA256(); done {
				t.Errorf("%s: the upload counts as read", name)
			}
		}
		if err == nil || !strings.Contains(err.Error(), "no valid answer") {
			t.Errorf("%s: %v, want it refused", name, err)
		}
		cancel()
	}
}

// The memory of the process that runs the call bounds an upload it reads as a whole, and not a download, which goes
// on while other calls hold all of it.
func TestRemoteFilesCountAsMemoryOfTheirCall(t *testing.T) {
	resolved, dir := newRelease(t)
	write(t, filepath.Join(dir, "in"), make([]byte, 2<<20))
	ctx, cancel := context.WithTimeout(localfile.WithOpener(context.Background(), localfiletest.Apart{}), 30*time.Second)
	defer cancel()
	budget := membudget.New(1<<20, 4<<20)
	share, err := budget.Admit(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer share.Release()
	holder, err := budget.Admit(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	holding, own := membudget.With(ctx, holder), membudget.With(ctx, share)
	whole, err := localfile.OpenUpload(holding, resolved, filepath.Join(dir, "in"))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := io.Copy(io.Discard, membudget.Reader(holding, whole)); err != nil || n != 2<<20 {
		t.Fatalf("the upload of the holder = %d bytes, %v", n, err)
	}

	down, err := localfile.CreateDownload(own, resolved, filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	service, conn := net.Pipe()
	go func() { _, _ = service.Write(make([]byte, 4<<20)); _ = service.Close() }()
	if n, err := down.ReadFrom(membudget.Conn(own, conn)); err != nil || n != 4<<20 || down.Commit() != nil {
		t.Errorf("ReadFrom() = %d, %v, want the whole download", n, err)
	}
	short, end := context.WithTimeout(own, 100*time.Millisecond)
	defer end()
	second, err := localfile.OpenUpload(own, resolved, filepath.Join(dir, "in"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, membudget.Reader(short, second)); !errors.Is(err, context.DeadlineExceeded) || !share.Expired() {
		t.Errorf("a second upload without memory = %v, want the end of its time", err)
	}
}

package localfile

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/membudget"
)

func TestACallWithoutOpenerOpensNothing(t *testing.T) {
	ctx := context.Background()
	up, upErr := OpenUpload(ctx, nil, "/x")
	part, partErr := OpenUploadRange(ctx, nil, "/x", Range{Length: ToEnd}, 1)
	download, downloadErr := CreateDownload(ctx, nil, "/x")
	for _, err := range []error{upErr, partErr, downloadErr} {
		if !errors.Is(err, ErrNoOpener) {
			t.Errorf("err = %v, want ErrNoOpener", err)
		}
	}
	if up != nil || part != nil || download != nil {
		t.Error("a file was returned without an opener")
	}
}

type memoryFile struct {
	DownloadFile
	bytes.Buffer
}

func (f *memoryFile) Write(p []byte) (int, error)         { return f.Buffer.Write(p) }
func (f *memoryFile) ReadFrom(r io.Reader) (int64, error) { return f.Buffer.ReadFrom(r) }
func (f *memoryFile) OpenUpload(context.Context, *config.Resolved, string) (UploadFile, error) {
	return nil, nil
}
func (f *memoryFile) OpenUploadRange(context.Context, *config.Resolved, string, Range, int64) (UploadFile, error) {
	return nil, nil
}
func (f *memoryFile) CreateDownload(context.Context, *config.Resolved, string) (DownloadFile, error) {
	return f, nil
}

// A download takes no memory of its call however large it is, so it goes on while others hold all of it.
func TestADownloadCountsOnlyUntilTheFileHasIt(t *testing.T) {
	b := membudget.New(1<<20, 1<<20)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	share, err := b.Admit(ctx, 1<<19)
	if err != nil {
		t.Fatal(err)
	}
	defer share.Release()
	other, err := b.Admit(ctx, 1<<19)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Release()
	// The other call reads on beyond the budget, so this one could not.
	if _, err := io.Copy(io.Discard, membudget.Reader(membudget.With(ctx, other), strings.NewReader(strings.Repeat("x", 1<<20)))); err != nil {
		t.Fatal(err)
	}
	file := &memoryFile{}
	ctx = membudget.With(ctx, share)
	download, err := CreateDownload(WithOpener(ctx, file), nil, "/x")
	if err != nil {
		t.Fatal(err)
	}
	service, conn := net.Pipe()
	go func() {
		_, _ = service.Write(make([]byte, 4<<20))
		_ = service.Close()
	}()
	if n, err := download.ReadFrom(membudget.Conn(ctx, conn)); err != nil || n != 4<<20 || file.Len() != 4<<20 {
		t.Errorf("ReadFrom() = %d, %v, want the whole download", n, err)
	}
	if _, err := download.Write([]byte("more")); err != nil || file.Len() != 4<<20+4 {
		t.Errorf("Write() = %v, want it in the file", err)
	}
}

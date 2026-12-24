package localfile

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// errRemoteAnswer reports an answer of the other process that does not fit what it was asked.
var errRemoteAnswer = errors.New("the caller of the tool call sent no valid answer about its local file")

// Ask carries a request with data to the Server of the call and returns its answer. The n bytes that come with it are
// in into. It fails once the call ended.
type Ask func(request, data, into []byte) (answer []byte, n int, err error)

// Remote opens the local files of a call through ask.
func Remote(ask Ask) Opener { return &remote{ask: ask} }

type remote struct {
	ask  Ask
	last atomic.Int64 // the number of the file opened last
}

// remoteFile is what the two kinds of files have in common.
type remoteFile struct {
	*remote
	ctx       context.Context
	id        int64
	direction config.LocalFiles
}

func (f *remoteFile) do(req fileRequest, data, into []byte) (fileAnswer, int, error) {
	req.File = f.id
	var answer fileAnswer
	raw, n, err := f.ask(encodeMessage(req), data, into)
	if err != nil {
		return answer, 0, err
	}
	if json.Unmarshal(raw, &answer) != nil {
		return fileAnswer{}, 0, errRemoteAnswer
	}
	if answer.Error == nil {
		return answer, n, nil
	}
	err = answer.Error.error(f.direction)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		// The call ended for its caller first. Here it ends at once as well, and what follows must see that.
		select {
		case <-f.ctx.Done():
			err = f.ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return answer, n, err
}

func (r *remote) file(ctx context.Context, direction config.LocalFiles) *remoteFile {
	return &remoteFile{remote: r, ctx: ctx, id: r.last.Add(1), direction: direction}
}

// OpenUpload implements Opener.
func (r *remote) OpenUpload(ctx context.Context, resolved *config.Resolved, path string) (UploadFile, error) {
	return r.openUpload(ctx, resolved, fileRequest{Path: path}, MaxFileBytes)
}

// OpenUploadRange implements Opener.
func (r *remote) OpenUploadRange(ctx context.Context, resolved *config.Resolved, path string, part Range,
	maxLength int64) (UploadFile, error) {
	return r.openUpload(ctx, resolved, fileRequest{Path: path, Range: &part, MaxLength: maxLength}, maxLength)
}

func (r *remote) openUpload(ctx context.Context, resolved *config.Resolved, req fileRequest,
	largest int64) (UploadFile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	u := &remoteUpload{remoteFile: r.file(ctx, config.LocalFilesRead), name: filepath.Base(filepath.Clean(req.Path))}
	req.Op = opOpen
	if resolved != nil {
		req.Dirs = resolved.Files.Read
	}
	answer, _, err := u.do(req, nil, nil)
	if err != nil {
		return nil, err
	}
	if answer.Size < 0 || answer.Size > largest {
		_ = u.Close()
		return nil, errRemoteAnswer
	}
	u.size = answer.Size
	return u, nil
}

// remoteUpload is an Upload of the Server.
type remoteUpload struct {
	*remoteFile
	name string
	size int64

	mu sync.Mutex // an HTTP client may close a body while it reads it
	// ahead reads a piece ahead, since every answer costs a round trip.
	ahead        *bufio.Reader
	read         int64
	sum          string
	done, closed bool
}

func (u *remoteUpload) FileName() string { return u.name }
func (u *remoteUpload) FileSize() int64  { return u.size }

// Read is Upload.Read, which runs in the Server.
func (u *remoteUpload) Read(p []byte) (int, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch err := u.ctx.Err(); {
	case err != nil:
		return 0, err
	case u.closed:
		return 0, failure("reading", os.ErrClosed)
	case u.done:
		return 0, io.EOF
	}
	if u.ahead == nil {
		u.ahead = bufio.NewReaderSize(uploadPieces{u}, int(min(u.size-u.read+1, MaxPiece)))
	}
	n, err := u.ahead.Read(p)
	if err == io.EOF {
		u.done, u.ahead = true, nil
	}
	return n, err
}

// uploadPieces asks for the content of an upload. The caller holds u.mu.
type uploadPieces struct{ u *remoteUpload }

func (r uploadPieces) Read(p []byte) (int, error) {
	u := r.u
	p = p[:min(len(p), MaxPiece)]
	answer, n, err := u.do(fileRequest{Op: opRead, Size: int64(len(p))}, nil, p)
	u.read += int64(n)
	switch {
	case u.read > u.size:
		return 0, errRemoteAnswer
	case err != nil:
		return n, err
	case answer.End && u.read == u.size && isSHA256(answer.SHA256):
		u.sum = answer.SHA256
		return n, io.EOF
	case answer.End, n == 0:
		return 0, errRemoteAnswer
	}
	return n, nil
}

// SHA256 is Upload.SHA256.
func (u *remoteUpload) SHA256() (string, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.sum, u.done
}

// Close releases the file.
func (u *remoteUpload) Close() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.closed {
		return nil
	}
	u.closed, u.ahead = true, nil
	_, _, err := u.do(fileRequest{Op: opClose}, nil, nil)
	return err
}

// CreateDownload implements Opener.
func (r *remote) CreateDownload(ctx context.Context, resolved *config.Resolved, path string) (DownloadFile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d := &remoteDownload{remoteFile: r.file(ctx, config.LocalFilesWrite), largest: MaxFileBytes}
	req := fileRequest{Op: opCreate, Path: path}
	if resolved != nil {
		req.Dirs = resolved.Files.Write
	}
	if _, _, err := d.do(req, nil, nil); err != nil {
		return nil, err
	}
	return d, nil
}

// remoteDownload is a Download of the Server, which checks the content and keeps the first error of it.
type remoteDownload struct {
	*remoteFile
	written int64
	// largest is the most bytes the file may hold.
	largest  int64
	sum      string
	finished bool
}

// Size returns the number of bytes written so far.
func (d *remoteDownload) Size() int64 { return d.written }

// SHA256 is Download.SHA256.
func (d *remoteDownload) SHA256() (string, bool) { return d.sum, d.sum != "" }

// ExpectSize is Download.ExpectSize.
func (d *remoteDownload) ExpectSize(size int64) error {
	_, _, err := d.do(fileRequest{Op: opSize, Size: size}, nil, nil)
	if err == nil {
		d.largest = size
	}
	return err
}

// ExpectSHA256 is Download.ExpectSHA256.
func (d *remoteDownload) ExpectSHA256(sum string) error {
	_, _, err := d.do(fileRequest{Op: opChecksum, SHA256: sum}, nil, nil)
	return err
}

// Write is Download.Write.
func (d *remoteDownload) Write(p []byte) (int, error) {
	total := 0
	for {
		if d.finished {
			return total, errFinished
		}
		if err := d.ctx.Err(); err != nil {
			return total, err
		}
		piece := p[total:min(len(p), total+MaxPiece)]
		if _, _, err := d.do(fileRequest{Op: opWrite}, piece, nil); err != nil {
			return total, err
		}
		d.written += int64(len(piece))
		if total += len(piece); total == len(p) {
			return total, nil
		}
	}
}

// ReadFrom is Download.ReadFrom. It writes whole pieces, since every one costs a round trip, and reads the next one
// meanwhile.
func (d *remoteDownload) ReadFrom(r io.Reader) (int64, error) {
	left := d.largest - d.written + 1
	r = io.LimitReader(r, left)
	piece, next := make([]byte, min(left, MaxPiece)), make([]byte, min(left, MaxPiece))
	before := d.written
	written := make(chan error, 1)
	written <- nil
	for {
		n, readErr := readPiece(r, piece)
		if err := <-written; err != nil {
			return d.written - before, err
		}
		if readErr != nil {
			_, err := d.Write(piece[:n])
			if err == nil && readErr != io.EOF {
				err = readErr
			}
			return d.written - before, err
		}
		go func(full []byte) {
			_, err := d.Write(full)
			written <- err
		}(piece)
		piece, next = next, piece
	}
}

// readPiece fills piece. Unlike io.ReadFull it returns the error of r as it is, since a body that was cut off must
// not pass for the end of the content.
func readPiece(r io.Reader, piece []byte) (n int, err error) {
	for n < len(piece) && err == nil {
		var more int
		more, err = r.Read(piece[n:])
		n += more
	}
	return n, err
}

// Commit is Download.Commit. Once the Server has the request, its answer counts, even where the call ends meanwhile.
func (d *remoteDownload) Commit() error {
	if d.finished {
		return errFinished
	}
	if err := d.ctx.Err(); err != nil {
		_ = d.Abort()
		return err
	}
	d.finished = true
	answer, _, err := d.do(fileRequest{Op: opCommit}, nil, nil)
	if err != nil {
		return err
	}
	if answer.Replaced {
		capability.ReportReplaced(d.ctx)
	}
	if !isSHA256(answer.SHA256) {
		return errRemoteAnswer
	}
	d.sum = answer.SHA256
	return nil
}

// Abort is Download.Abort.
func (d *remoteDownload) Abort() error {
	if d.finished {
		return nil
	}
	d.finished = true
	_, _, err := d.do(fileRequest{Op: opClose}, nil, nil)
	return err
}

package localfile

import (
	"context"
	"errors"
	"io"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/membudget"
)

// UploadFile is a file opened for an upload, see Upload for what each method promises.
type UploadFile interface {
	io.ReadCloser
	FileName() string
	FileSize() int64
	SHA256() (string, bool)
}

// DownloadFile is a file being written for a download, see Download for what each method promises.
type DownloadFile interface {
	io.Writer
	io.ReaderFrom
	Size() int64
	SHA256() (string, bool)
	ExpectSize(size int64) error
	ExpectSHA256(sum string) error
	Commit() error
	Abort() error
}

// Opener opens the local files of one call. An implementation returns an untyped nil file with an error.
type Opener interface {
	OpenUpload(ctx context.Context, resolved *config.Resolved, path string) (UploadFile, error)
	OpenUploadRange(ctx context.Context, resolved *config.Resolved, path string, r Range, maxLength int64) (UploadFile, error)
	CreateDownload(ctx context.Context, resolved *config.Resolved, path string) (DownloadFile, error)
}

// ErrNoOpener reports a call that was not told who opens its local files. Nothing was opened.
var ErrNoOpener = errors.New("this call cannot open local files: no opener was supplied")

type openerKey struct{}

// WithOpener returns a context whose call opens its local files through opener.
func WithOpener(ctx context.Context, opener Opener) context.Context {
	return context.WithValue(ctx, openerKey{}, opener)
}

// OpenerOf returns the opener of the call, nil if it has none.
func OpenerOf(ctx context.Context) Opener {
	opener, _ := ctx.Value(openerKey{}).(Opener)
	return opener
}

// OpenUpload opens a file to upload through the opener of the call, see OpenForUpload.
func OpenUpload(ctx context.Context, resolved *config.Resolved, path string) (UploadFile, error) {
	if opener := OpenerOf(ctx); opener != nil {
		return opener.OpenUpload(ctx, resolved, path)
	}
	return nil, ErrNoOpener
}

// OpenUploadRange opens part of a file to upload through the opener of the call, see OpenRangeForUpload.
func OpenUploadRange(ctx context.Context, resolved *config.Resolved, path string, r Range, maxLength int64) (UploadFile, error) {
	if opener := OpenerOf(ctx); opener != nil {
		return opener.OpenUploadRange(ctx, resolved, path, r, maxLength)
	}
	return nil, ErrNoOpener
}

// CreateDownload prepares a download through the opener of the call, see CreateForDownload.
func CreateDownload(ctx context.Context, resolved *config.Resolved, path string) (DownloadFile, error) {
	if opener := OpenerOf(ctx); opener != nil {
		download, err := opener.CreateDownload(ctx, resolved, path)
		if err != nil || membudget.From(ctx) == nil {
			return download, err
		}
		return passedOn{download, ctx}, nil
	}
	return nil, ErrNoOpener
}

// passedOn is a download whose content no longer counts as memory of its call once the file has it.
type passedOn struct {
	DownloadFile
	ctx context.Context
}

func (d passedOn) Write(p []byte) (int, error) {
	defer membudget.PassedOn(d.ctx)
	return d.DownloadFile.Write(p)
}

func (d passedOn) ReadFrom(r io.Reader) (int64, error) {
	defer membudget.PassedOn(d.ctx)
	return d.DownloadFile.ReadFrom(passingReader{r, d.ctx})
}

// passingReader is read by a file, which has written what one read returned when it reads again, or holds pieces of
// bounded size (see remoteDownload).
type passingReader struct {
	r   io.Reader
	ctx context.Context
}

func (p passingReader) Read(b []byte) (int, error) {
	membudget.PassedOn(p.ctx)
	return p.r.Read(b)
}

// InProcess opens local files in the running process.
type InProcess struct{}

// OpenUpload implements Opener with OpenForUpload.
func (InProcess) OpenUpload(ctx context.Context, resolved *config.Resolved, path string) (UploadFile, error) {
	return asUploadFile(OpenForUpload(ctx, resolved, path))
}

// OpenUploadRange implements Opener with OpenRangeForUpload.
func (InProcess) OpenUploadRange(ctx context.Context, resolved *config.Resolved, path string, r Range, maxLength int64) (UploadFile, error) {
	return asUploadFile(OpenRangeForUpload(ctx, resolved, path, r, maxLength))
}

// CreateDownload implements Opener with CreateForDownload.
func (InProcess) CreateDownload(ctx context.Context, resolved *config.Resolved, path string) (DownloadFile, error) {
	download, err := CreateForDownload(ctx, resolved, path)
	if err != nil {
		return nil, err // a nil *Download would not compare equal to nil
	}
	return download, nil
}

func asUploadFile(upload *Upload, err error) (UploadFile, error) {
	if err != nil {
		return nil, err
	}
	return upload, nil
}

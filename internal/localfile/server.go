package localfile

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

var (
	errForeignFile = errors.New("the vault process asked for a local file this call may not use; nothing was opened")
	errUnknownFile = errors.New("the vault process named a local file that is not open")
)

// Server opens and moves the local files of one call for the process that runs it, with the opener of its context.
type Server struct {
	ctx       context.Context
	resolved  *config.Resolved
	direction config.LocalFiles

	mu        sync.Mutex
	uploads   map[int64]UploadFile
	downloads map[int64]*servedDownload
	piece     []byte

	ended             atomic.Bool
	written, replaced atomic.Bool
}

// servedDownload is a download with the function that ends its context.
type servedDownload struct {
	DownloadFile
	cancel   context.CancelFunc
	replaced bool
}

// NewServer returns the Server of the call of ctx, whose tool uses local files in direction, empty for one that uses
// none, through the connection resolved describes.
func NewServer(ctx context.Context, resolved *config.Resolved, direction config.LocalFiles) *Server {
	return &Server{ctx: ctx, resolved: resolved, direction: direction, uploads: map[int64]UploadFile{},
		downloads: map[int64]*servedDownload{}}
}

// Finished reports whether a download of the call was finished, and whether one replaced a file.
func (s *Server) Finished() (written, replaced bool) { return s.written.Load(), s.replaced.Load() }

// Close closes what is still open, and removes every download that was not finished. If an operation is under way, it
// does so once that ended. No request opens anything afterwards.
func (s *Server) Close() {
	s.ended.Store(true)
	s.sweep()
}

func (s *Server) sweep() {
	if !s.mu.TryLock() {
		return // Answer holds it, and sweeps when it ends
	}
	defer s.mu.Unlock()
	for id := range s.uploads {
		_ = s.close(id)
	}
	for id := range s.downloads {
		_ = s.close(id)
	}
}

// Answer carries out one request with data. The data it returns is valid until the next request. Where ctx ends, the
// other process no longer waits for the answer, and a download that is not finished yet is not.
func (s *Server) Answer(ctx context.Context, request, data []byte) (answer, answerData []byte) {
	s.mu.Lock()
	var req fileRequest
	var done fileAnswer
	err := json.Unmarshal(request, &req)
	switch {
	case err != nil:
	case s.ended.Load():
		err = context.Canceled
	default:
		done, answerData, err = s.carryOut(ctx, req, data)
	}
	done.Error = failOf(err)
	s.mu.Unlock()
	if s.ended.Load() {
		s.sweep()
	}
	return encodeMessage(done), answerData
}

func (s *Server) carryOut(ctx context.Context, req fileRequest, data []byte) (done fileAnswer, read []byte, err error) {
	upload, download := s.uploads[req.File], s.downloads[req.File]
	switch req.Op {
	case opOpen:
		done.Size, err = s.open(req)
		return done, nil, err
	case opCreate:
		return done, nil, s.create(req)
	case opClose:
		return done, nil, s.close(req.File)
	case opRead:
		if upload != nil {
			return s.read(upload, req.Size)
		}
	case opWrite, opSize, opChecksum, opCommit:
		if download != nil {
			done, err = s.change(ctx, download, req, data)
			return done, nil, err
		}
	}
	return done, nil, errUnknownFile
}

// released returns the connection with the directories of req alone, if the call uses files in direction and releases
// each of them itself.
func (s *Server) released(req fileRequest, direction config.LocalFiles) (*config.Resolved, error) {
	if s.direction != direction || s.resolved == nil || s.uploads[req.File] != nil || s.downloads[req.File] != nil {
		return nil, errForeignFile
	}
	own := s.resolved.Files.Read
	if direction == config.LocalFilesWrite {
		own = s.resolved.Files.Write
	}
	for _, dir := range req.Dirs {
		if !slices.Contains(own, dir) {
			return nil, errForeignFile
		}
	}
	resolved := *s.resolved
	resolved.Files = config.Files{Read: req.Dirs, Write: req.Dirs}
	return &resolved, nil
}

func (s *Server) open(req fileRequest) (int64, error) {
	resolved, err := s.released(req, config.LocalFilesRead)
	if err != nil {
		return 0, err
	}
	var upload UploadFile
	if req.Range == nil {
		upload, err = OpenUpload(s.ctx, resolved, req.Path)
	} else {
		upload, err = OpenUploadRange(s.ctx, resolved, req.Path, *req.Range, req.MaxLength)
	}
	if err != nil {
		return 0, err
	}
	s.uploads[req.File] = upload
	return upload.FileSize(), nil
}

func (s *Server) create(req fileRequest) error {
	resolved, err := s.released(req, config.LocalFilesWrite)
	if err != nil {
		return err
	}
	served := &servedDownload{}
	// The process that runs the call reports a replaced file, in the audit lines of its outcome.
	ctx := capability.WithReplacedReporter(s.ctx, func() { served.replaced = true })
	ctx, served.cancel = context.WithCancel(ctx)
	if served.DownloadFile, err = CreateDownload(ctx, resolved, req.Path); err != nil {
		served.cancel()
		return err
	}
	s.downloads[req.File] = served
	return nil
}

func (s *Server) read(upload UploadFile, size int64) (done fileAnswer, read []byte, err error) {
	if s.piece == nil {
		s.piece = make([]byte, MaxPiece)
	}
	n, err := upload.Read(s.piece[:min(max(size, 0), MaxPiece)])
	if err == io.EOF {
		done.End, err = true, nil
		done.SHA256, _ = upload.SHA256()
	}
	return done, s.piece[:n], err
}

func (s *Server) change(ctx context.Context, download *servedDownload, req fileRequest, data []byte) (done fileAnswer, err error) {
	switch req.Op {
	case opWrite:
		_, err = download.Write(data)
	case opSize:
		err = download.ExpectSize(req.Size)
	case opChecksum:
		err = download.ExpectSHA256(req.SHA256)
	case opCommit:
		delete(s.downloads, req.File)
		defer download.cancel()
		defer context.AfterFunc(ctx, download.cancel)()
		if ctx.Err() != nil {
			download.cancel() // AfterFunc runs beside Commit
		}
		if err = download.Commit(); err == nil {
			s.written.Store(true)
			done.SHA256, _ = download.SHA256()
			if done.Replaced = download.replaced; done.Replaced {
				s.replaced.Store(true)
			}
		}
	}
	return done, err
}

func (s *Server) close(id int64) error {
	if upload := s.uploads[id]; upload != nil {
		delete(s.uploads, id)
		return upload.Close()
	}
	if download := s.downloads[id]; download != nil {
		delete(s.downloads, id)
		defer download.cancel()
		return download.Abort()
	}
	return nil
}

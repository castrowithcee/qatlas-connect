// Package localfiletest opens local files for tests the way a tool call does that runs in another process than its
// caller.
package localfiletest

import (
	"bytes"
	"context"
	"fmt"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
)

// Apart is an opener whose files are open in a localfile.Server, reached only by the messages of localfile.Remote.
type Apart struct{}

// OpenUpload implements localfile.Opener.
func (Apart) OpenUpload(ctx context.Context, resolved *config.Resolved, path string) (localfile.UploadFile, error) {
	return remote(ctx, resolved, config.LocalFilesRead).OpenUpload(ctx, resolved, path)
}

// OpenUploadRange implements localfile.Opener.
func (Apart) OpenUploadRange(ctx context.Context, resolved *config.Resolved, path string, r localfile.Range,
	maxLength int64) (localfile.UploadFile, error) {
	return remote(ctx, resolved, config.LocalFilesRead).OpenUploadRange(ctx, resolved, path, r, maxLength)
}

// CreateDownload implements localfile.Opener.
func (Apart) CreateDownload(ctx context.Context, resolved *config.Resolved, path string) (localfile.DownloadFile, error) {
	return remote(ctx, resolved, config.LocalFilesWrite).CreateDownload(ctx, resolved, path)
}

func remote(ctx context.Context, resolved *config.Resolved, direction config.LocalFiles) localfile.Opener {
	return localfile.Remote(AskOf(ctx, localfile.NewServer(localfile.WithOpener(ctx, localfile.InProcess{}), resolved, direction)))
}

// AskOf returns the way to server for a call of ctx, which hands every message over as a copy of its own.
func AskOf(ctx context.Context, server *localfile.Server) localfile.Ask {
	return func(request, data, into []byte) ([]byte, int, error) {
		answer, sent := server.Answer(ctx, bytes.Clone(request), bytes.Clone(data))
		if len(data) > localfile.MaxPiece || len(sent) > len(into) || bytes.ContainsRune(append(request, answer...), '\n') {
			panic(fmt.Sprintf("the messages %s and %s do not fit the channel of a call", request, answer))
		}
		return bytes.Clone(answer), copy(into, sent), nil
	}
}

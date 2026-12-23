package application

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/localfile"
)

// withLocalFiles tells the handler who opens its local files: whoever the caller of Invoke named, and this
// process otherwise.
func withLocalFiles(ctx context.Context) context.Context {
	if localfile.OpenerOf(ctx) != nil {
		return ctx
	}
	return localfile.WithOpener(ctx, localfile.InProcess{})
}

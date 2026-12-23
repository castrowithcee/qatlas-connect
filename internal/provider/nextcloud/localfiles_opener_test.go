package nextcloud

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/localfile"
)

// withFiles gives a direct handler call the opener the application supplies.
func withFiles(ctx context.Context) context.Context {
	return localfile.WithOpener(ctx, localfile.InProcess{})
}

package penpot

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/localfile"
)

// withOpener gives a direct handler call the opener the application supplies.
func withOpener(ctx context.Context) context.Context {
	return localfile.WithOpener(ctx, localfile.InProcess{})
}

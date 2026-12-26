package penpot

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/localfile/localfiletest"
)

// withOpener gives a direct handler call an opener as the application supplies it to a call in the vault process.
func withOpener(ctx context.Context) context.Context {
	return localfile.WithOpener(ctx, localfiletest.Apart{})
}

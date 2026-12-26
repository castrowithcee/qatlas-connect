package application

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// A piece of a local file has to fit into one message of the vault process.
const _ = uint(vaultproc.MaxFileData - localfile.MaxPiece)

// withLocalFiles tells the handler who opens its local files: whoever the caller of Invoke named, and this
// process otherwise.
func withLocalFiles(ctx context.Context) context.Context {
	if localfile.OpenerOf(ctx) != nil {
		return ctx
	}
	return localfile.WithOpener(ctx, localfile.InProcess{})
}

// writtenWithoutOutcome is the error of a delegated call that finished a local file and whose outcome did not arrive,
// and nil for one that finished none. It reports a file that was replaced, as the lost audit lines would have.
func writtenWithoutOutcome(ctx context.Context, files *localfile.Server, descriptor capability.Descriptor) error {
	written, replaced := files.Finished()
	if !written {
		return nil
	}
	if replaced {
		capability.ReportReplaced(ctx)
	}
	return &provider.Error{Class: provider.ClassProviderError, Op: descriptor.ID, Message: "the local file was written, " +
		"but the vault process ended or was locked before the result of the call arrived"}
}

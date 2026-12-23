package localfile

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// TestValidName checks the colon refusal on its own: filepath.IsLocal refuses colons too, so no test through
// OpenForUpload or CreateForDownload notices when validName stops doing so.
func TestValidName(t *testing.T) {
	if !validName(`sub\file.txt`) {
		t.Error("a plain name is refused")
	}
	if validName("file.txt:stream") {
		t.Error("the name of an alternate data stream is accepted")
	}
}

// The stream exists, so the upload is not refused for a missing file.
func TestOpenForUploadStreamName(t *testing.T) {
	tr := newTree(t)
	path := filepath.Join(tr.read, "file.txt:stream")
	writeFile(t, path, "hidden")
	_, err := OpenForUpload(context.Background(), tr.resolved(), path)
	checkPathError(t, err, reasonOutside)
}

func TestCreateForDownloadStreamName(t *testing.T) {
	tr := newTree(t)
	base := filepath.Join(tr.write, "new.txt")
	_, err := download(capability.WithConfirmed(context.Background()), tr.resolved(), base+":stream", "data")
	checkPathError(t, err, reasonOutside)
	if _, err := os.Lstat(base); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the base file of the stream: %v", err)
	}
	checkNoTemp(t, tr.write)
}

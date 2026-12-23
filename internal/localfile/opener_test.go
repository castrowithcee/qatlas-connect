package localfile

import (
	"context"
	"errors"
	"testing"
)

func TestACallWithoutOpenerOpensNothing(t *testing.T) {
	ctx := context.Background()
	up, upErr := OpenUpload(ctx, nil, "/x")
	part, partErr := OpenUploadRange(ctx, nil, "/x", Range{Length: ToEnd}, 1)
	download, downloadErr := CreateDownload(ctx, nil, "/x")
	for _, err := range []error{upErr, partErr, downloadErr} {
		if !errors.Is(err, ErrNoOpener) {
			t.Errorf("err = %v, want ErrNoOpener", err)
		}
	}
	if up != nil || part != nil || download != nil {
		t.Error("a file was returned without an opener")
	}
}

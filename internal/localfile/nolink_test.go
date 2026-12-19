package localfile

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// commitWithoutLinks downloads "data" to path and commits it as on a volume without hard links. before runs
// where the link would have been made and gets the path of the temporary file.
func commitWithoutLinks(t *testing.T, tr tree, path string, before func(temp string)) error {
	t.Helper()
	d, err := CreateForDownload(context.Background(), tr.resolved(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Write([]byte("data")); err != nil {
		t.Fatal(err)
	}
	d.link = func(oldname, _ string) error {
		before(filepath.Join(filepath.Dir(path), oldname))
		return errors.ErrUnsupported
	}
	return d.Commit()
}

func TestDownloadWithoutHardLinks(t *testing.T) {
	t.Run("new file", func(t *testing.T) {
		tr := newTree(t)
		path := filepath.Join(tr.write, "new.txt")
		if err := commitWithoutLinks(t, tr, path, func(string) {}); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, path); got != "data" {
			t.Errorf("content = %q, want the whole download", got)
		}
		checkNoTemp(t, tr.write)
	})

	t.Run("target appears during the transfer", func(t *testing.T) {
		tr := newTree(t)
		path := filepath.Join(tr.write, "new.txt")
		err := commitWithoutLinks(t, tr, path, func(string) { writeFile(t, path, "other") })
		if !errors.Is(err, ErrOverwriteNeedsConfirmation) {
			t.Errorf("Commit() = %v, want %v", err, ErrOverwriteNeedsConfirmation)
		}
		if got := readFile(t, path); got != "other" {
			t.Errorf("content = %q, want the existing file unchanged", got)
		}
		checkNoTemp(t, tr.write)
	})

	t.Run("rename fails", func(t *testing.T) {
		tr := newTree(t)
		path := filepath.Join(tr.write, "new.txt")
		err := commitWithoutLinks(t, tr, path, func(temp string) {
			if err := os.Remove(temp); err != nil {
				t.Fatal(err)
			}
		})
		if err == nil {
			t.Error("Commit() succeeded without the temporary file")
		}
		checkNoPath(t, err)
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Lstat() = %v, want no empty file left behind", err)
		}
	})
}

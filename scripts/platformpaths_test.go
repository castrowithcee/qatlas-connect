package scripts

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	osBuildTag = regexp.MustCompile(`\b(linux|darwin|windows|unix|freebsd|netbsd|openbsd|ios|android)\b`)
	nameSuffix = regexp.MustCompile(`_(windows|darwin|linux|unix)(_test)?\.go$`)
)

// TestPlatformPaths checks that scripts/platform-paths, which ci.yml reads to decide whether Windows and macOS
// run, matches every Go file named for an operating system or built only for some.
func TestPlatformPaths(t *testing.T) {
	patterns := platformPatterns(t)
	covered := func(path string) bool {
		for _, p := range patterns {
			if p.MatchString(path) {
				return true
			}
		}
		return false
	}
	err := filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel("..", p)
		rel = filepath.ToSlash(rel)
		if strings.HasSuffix(rel, ".go") && platformSpecific(t, p, rel) && !covered(rel) {
			t.Errorf("%s is platform specific but no pattern in scripts/platform-paths matches it", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !covered("go.mod") || covered("internal/tui/model.go") {
		t.Error("platform-paths must match go.mod and not the TUI")
	}
}

func platformPatterns(t *testing.T) []*regexp.Regexp {
	data, err := os.ReadFile("platform-paths")
	if err != nil {
		t.Fatal(err)
	}
	var patterns []*regexp.Regexp
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if line == "" { // grep -f treats an empty pattern as matching every path
			t.Fatal("platform-paths holds an empty line")
		}
		patterns = append(patterns, regexp.MustCompile(line))
	}
	return patterns
}

// platformSpecific reports whether a Go file is named for an operating system or has a build condition on one.
func platformSpecific(t *testing.T, path, rel string) bool {
	if nameSuffix.MatchString(rel) {
		return true
	}
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(src), "\n") {
		if cond, ok := strings.CutPrefix(line, "//go:build "); ok {
			return osBuildTag.MatchString(cond)
		}
		if strings.HasPrefix(line, "package ") {
			break
		}
	}
	return false
}

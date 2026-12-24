package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPathEnvironmentNames(t *testing.T) {
	home := t.TempDir()
	// The default location is fixed: a directory of an earlier version beside it is not read.
	if err := os.MkdirAll(filepath.Join(home, ".qatlas", "cli"), 0o700); err != nil {
		t.Fatal(err)
	}
	current := filepath.Join(home, ".qatlas", "connect", "config.yaml")
	for name, c := range map[string]struct {
		env  map[string]string
		want string
	}{
		"config":    {map[string]string{"QCONNECT_CONFIG": "/n/c.yaml"}, "/n/c.yaml"},
		"home":      {map[string]string{"QCONNECT_HOME": "/n"}, filepath.Join("/n", "config.yaml")},
		"old names": {map[string]string{"QATLAS_CONFIG": "/o/c.yaml", "QATLAS_CLI_HOME": "/o"}, current},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			for _, k := range []string{"QCONNECT_CONFIG", "QATLAS_CONFIG", "QCONNECT_HOME", "QATLAS_CLI_HOME"} {
				t.Setenv(k, c.env[k])
			}
			if got, err := Path(""); err != nil || got != c.want {
				t.Fatalf("Path = %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

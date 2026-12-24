//go:build linux || darwin

package selfupdate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-connect/internal/selfupdate/selfupdatetest"
)

// A link or a copy named qatlas that an earlier release left beside qconnect stays as it is through an
// update and a rollback.
func TestUpdateAndRollbackLeaveTheFormerNameAlone(t *testing.T) {
	signer := releasetest.NewSigner(t)
	for name, make := range map[string]func(path string) error{
		"link": func(path string) error { return os.Symlink("qconnect", path) },
		"copy": func(path string) error { return os.WriteFile(path, []byte("former"), 0o755) },
	} {
		t.Run(name, func(t *testing.T) {
			server := selfupdatetest.NewServer(t, programRelease(t, signer, "v3.12.0"))
			prefix, current := installedPrefix(t)
			former := filepath.Join(prefix, "bin", "qatlas")
			if err := make(former); err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(former)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := clientFor(server, signer, "v3.11.0", current).Update(context.Background()); err != nil {
				t.Fatal(err)
			}
			server.Set(programRelease(t, signer, "v3.11.0"))
			if _, err := rollback(t, clientFor(server, signer, "v3.12.0", current), "v3.11.0"); err != nil {
				t.Fatal(err)
			}
			after, err := os.Lstat(former)
			if err != nil || !os.SameFile(before, after) {
				t.Errorf("%s was replaced: %v", former, err)
			}
			assertRegular(t, current, newBinary)
		})
	}
}

// A program that runs as qatlas, or a link to anything, is not updated, and nothing is changed.
func TestUpdateRefusesAnotherNameWithoutChanges(t *testing.T) {
	signer := releasetest.NewSigner(t)
	server := selfupdatetest.NewServer(t, programRelease(t, signer, "v3.1.0"))
	for name, install := range map[string]func(t *testing.T) (prefix, executable string){
		"former name": func(t *testing.T) (string, string) { return installedPrefixNamed(t, "qatlas") },
		"link": func(t *testing.T) (string, string) {
			prefix, executable := installedPrefix(t)
			link := filepath.Join(filepath.Dir(executable), "qatlas")
			if err := os.Symlink(executable, link); err != nil {
				t.Fatal(err)
			}
			return prefix, link
		},
	} {
		t.Run(name, func(t *testing.T) {
			prefix, executable := install(t)
			client := clientFor(server, signer, "v3.0.0", executable)
			forbidReplace(t, client)
			var unsupported *UnsupportedInstallationError
			result, err := client.Update(context.Background())
			if !errors.As(err, &unsupported) || result.Updated {
				t.Fatalf("Update() = %+v, %v, want it refused", result, err)
			}
			if name == "former name" && !strings.Contains(err.Error(), "bin/qconnect") {
				t.Errorf("the refusal names no next step: %v", err)
			}
			assertFile(t, executable, "old-binary")
			if name == "former name" {
				assertMissing(t, filepath.Join(prefix, "bin", "qconnect"))
			}
		})
	}
}

// rollback installs the older release tag through client, with a check that passes.
func rollback(t *testing.T, client *Client, tag string) (Result, error) {
	t.Helper()
	target, err := client.Target(context.Background(), tag)
	if err != nil {
		return Result{}, err
	}
	prepared, err := client.Prepare(context.Background(), target)
	if err != nil {
		return Result{}, err
	}
	if client.ValidateRollback == nil {
		client.ValidateRollback = func(context.Context, *Prepared) error { return nil }
	}
	return client.InstallPrepared(context.Background(), prepared)
}

// A rollback the validation refuses, or that cannot replace the program, leaves the installation as it was.
func TestFailedRollbackKeepsTheInstallation(t *testing.T) {
	for name, tweak := range map[string]func(*Client){
		"validation refuses": func(c *Client) {
			c.ValidateRollback = func(context.Context, *Prepared) error { return errors.New("does not read") }
		},
		"before replace fails": func(c *Client) {
			c.BeforeReplace = func(context.Context, Release) error { return errors.New("cannot lock") }
		},
		"no validation": func(c *Client) { c.ValidateRollback = nil },
	} {
		t.Run(name, func(t *testing.T) {
			signer := releasetest.NewSigner(t)
			server := selfupdatetest.NewServer(t, programRelease(t, signer, "v3.11.0"))
			prefix, current := installedPrefix(t)
			client := clientFor(server, signer, "v3.12.0", current)
			target, err := client.Target(context.Background(), "v3.11.0")
			if err != nil {
				t.Fatal(err)
			}
			prepared, err := client.Prepare(context.Background(), target)
			if err != nil {
				t.Fatal(err)
			}
			client.ValidateRollback = func(context.Context, *Prepared) error { return nil }
			tweak(client)
			if result, err := client.InstallPrepared(context.Background(), prepared); err == nil || result.Updated {
				t.Fatalf("InstallPrepared() = %+v, %v, want a refusal", result, err)
			}
			assertUntouched(t, prefix, current)
		})
	}
}

// Command releasegate decides whether a release may create its version tag. It reads its inputs from the
// environment of a GitHub Actions run (VERSION, GITHUB_REF, GITHUB_SHA, GITHUB_REPOSITORY, GITHUB_TOKEN and
// optionally GITHUB_API_URL) and asks the GitHub REST API for the tag and for the runs of the final check.
// It writes the reason of a refusal and, on success, the approved version to the file named by GITHUB_OUTPUT.
package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	if err := run(os.Getenv, os.Stdout, http.DefaultTransport); err != nil {
		os.Exit(1)
	}
}

// run reports the verdict on out and in GITHUB_OUTPUT; a non-nil error is a refusal.
func run(env func(string) string, out io.Writer, transport http.RoundTripper) error {
	version, ref, sha := env("VERSION"), env("GITHUB_REF"), env("GITHUB_SHA")
	api := &client{
		base:  strings.TrimRight(envOr(env, "GITHUB_API_URL", "https://api.github.com"), "/"),
		repo:  env("GITHUB_REPOSITORY"),
		token: env("GITHUB_TOKEN"),
		http:  &http.Client{Timeout: 30 * time.Second, Transport: transport},
	}
	var err error
	if api.repo == "" || api.token == "" || sha == "" {
		err = fmt.Errorf("GITHUB_REPOSITORY, GITHUB_TOKEN and GITHUB_SHA must be set")
	} else {
		err = decide(version, ref, sha,
			func() (bool, error) { return api.tagExists(version) },
			func() ([]workflowRun, error) { return api.finalCheckRuns(sha) })
	}
	if err == nil {
		fmt.Fprintf(out, "%s may be released from %s: the final check succeeded\n", version, sha)
		return writeOutput(env("GITHUB_OUTPUT"), "version", version)
	}
	// Newlines would end the annotation early.
	fmt.Fprintf(out, "::error::%s\n", strings.NewReplacer("\r", " ", "\n", " ").Replace(err.Error()))
	reason := reasonUnreadable
	if r, ok := errors.AsType[*refusal](err); ok {
		reason = r.reason
	}
	if werr := writeOutput(env("GITHUB_OUTPUT"), "reason", reason); werr != nil {
		fmt.Fprintf(out, "::error::%s\n", werr)
	}
	return err
}

// writeOutput appends key=value to the file path, if there is one.
func writeOutput(path, key, value string) error {
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(f, "%s=%s\n", key, value); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func envOr(env func(string) string, key, fallback string) string {
	if v := env(key); v != "" {
		return v
	}
	return fallback
}

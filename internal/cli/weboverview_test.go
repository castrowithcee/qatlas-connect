package cli

import (
	"bytes"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"
)

// The overview shows the configuration file as it is on every view, and says so when it cannot read it.
func TestWebOverviewFollowsTheConfiguration(t *testing.T) {
	path := writeWebConfig(t)
	setLaunchHome(t)
	open, _ := fakeOpener(t)
	opts := &Options{Redactor: &redact.Redactor{}, Opener: open}
	stderr := &syncBuffer{}
	codeCh := make(chan int, 1)
	go func() {
		codeCh <- run(newRootCommand(opts, sharedRegistry()), opts, []string{"web", "--config", path}, &bytes.Buffer{}, stderr)
	}()
	stopWebOnCleanup(t, codeCh)
	couplingURL := waitForURL(t, stderr)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	get := func(url string) string {
		resp, err := client.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return string(body)
	}
	get(couplingURL)
	overview, _, _ := strings.Cut(couplingURL, "?")
	get(overview) // without a vault the first view leads to the vault page

	counts := regexp.MustCompile(`<tr><td>bookstack</td>.*<td>(\d+)</td><td>(\d+)</td></tr>`)
	if page := get(overview); strings.Contains(page, "second-wiki") || counts.FindStringSubmatch(page) == nil {
		t.Fatalf("overview before the change: %s", page)
	}
	changed := strings.Replace(webTestConfig, "credentials:\n",
		"  second-wiki:\n    provider: bookstack\n    base_url: https://second.example.invalid\ncredentials:\n", 1)
	changed = strings.Replace(changed, "defaults:\n",
		"  second:\n    service: second-wiki\n    credential: reader\n    description: the second wiki\ndefaults:\n", 1)
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	page := get(overview)
	if !strings.Contains(page, "<td>second-wiki</td>") || !strings.Contains(page, "https://second.example.invalid") {
		t.Errorf("the new service is missing: %s", page)
	}
	if got := counts.FindStringSubmatch(page); got == nil || got[1] != "2" || got[2] != "2" {
		t.Errorf("counts of the provider = %v, want 2 connections, 2 configured", got)
	}

	if err := os.WriteFile(path, []byte("version: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	page = get(overview)
	if !strings.Contains(page, "The configuration could not be loaded") || strings.Contains(page, "second-wiki") ||
		!strings.Contains(page, "There is no vault yet") {
		t.Errorf("overview of an unreadable configuration: %s", page)
	}
}

//go:build linux || darwin

package cli

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// The first signal waits for a save in flight, the second one ends the program at once.
func TestASecondSignalEndsTheWebCommandDuringASave(t *testing.T) {
	path := writeWebConfig(t)
	setLaunchHome(t)
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	stderr := &syncBuffer{}
	cmd := exec.Command(program, "web", "--config", path)
	// Without a PATH there is no browser to open.
	cmd.Env = append(os.Environ(), runAsQatlasEnv+"=1", "PATH=", "XDG_RUNTIME_DIR="+t.TempDir(), pidRegistry(t))
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	save := newCredentialPost(t, waitForURL(t, stderr))
	store := config.NewStore(path, sharedRegistry())
	_, rev, err := store.LoadVersioned()
	if err != nil {
		t.Fatal(err)
	}
	err = store.Transact(rev, func(func(*config.Config) error) error {
		// This lock holds the save of the program.
		go save()
		time.Sleep(500 * time.Millisecond)
		_ = cmd.Process.Signal(syscall.SIGINT)
		time.Sleep(100 * time.Millisecond)
		// A closing terminal sends its hang-up twice; that must not cut the save short.
		_ = cmd.Process.Signal(syscall.SIGHUP)
		_ = cmd.Process.Signal(syscall.SIGHUP)
		select {
		case err := <-ended:
			t.Errorf("the first signal ended the program during a save: %v, %s", err, stderr)
			return nil
		case <-time.After(500 * time.Millisecond):
		}
		_ = cmd.Process.Signal(syscall.SIGINT)
		select {
		case <-ended:
		case <-time.After(2 * time.Second):
			t.Error("the second signal did not end the program")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// newCredentialPost couples with the web command at address and returns what sends the form of a new credential.
func newCredentialPost(t *testing.T, address string) func() {
	t.Helper()
	link, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	get := func(target string) []byte {
		resp, err := client.Get(target)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	get(link.String())
	base := "http://" + link.Host + strings.TrimSuffix(link.Path, "/")
	page := get(base + "/credentials/new?provider=bookstack")
	cfgver := regexp.MustCompile(`name="cfgver" value="([^"]+)"`).FindSubmatch(page)
	if cfgver == nil {
		t.Fatalf("no form: %s", page)
	}
	form := url.Values{"csrf": {csrfMatch(t, page)}, "cfgver": {string(cfgver[1])},
		"provider": {"bookstack"}, "name": {"second"}, "storage": {"env"},
		"envname_token-id": {"WEB_TEST_SECOND_ID"}, "envname_token-secret": {"WEB_TEST_SECOND_KEY"}}
	return func() {
		req, _ := http.NewRequest(http.MethodPost, base+"/credentials/new", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "http://"+link.Host)
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close()
		}
	}
}

package cli

import (
	"strings"
	"testing"
)

// proxyAddress is a proxy address with a password built here, so no source line holds it.
func proxyAddress() (address, password string) {
	password = strings.Join([]string{"proxy", "canary"}, "-")
	return "http://agent:" + password + "@proxy.invalid:3128", password
}

// proxySettingsRun is 'vault settings' on goos over an encrypted vault with a person at the terminal.
func proxySettingsRun(t *testing.T, goos string) (string, func(args ...string) (int, string, string)) {
	t.Helper()
	withVaultProxyOS(t, goos)
	dir := encryptedTokenFixture(t)
	withInteractive(t, true)
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	return dir, func(args ...string) (int, string, string) {
		return runWithInput(t, &Options{}, "", append([]string{"vault", "settings"}, append(args, "--config", configIn(dir))...)...)
	}
}

// The proxy flags set and show the values on macOS and Windows, refuse what cannot be stored, and never show
// the password.
func TestVaultSettingsProxyFlags(t *testing.T) {
	dir, run := proxySettingsRun(t, "darwin")
	address, password := proxyAddress()

	code, stdout, stderr := run("--proxy", address)
	if code != exitOK || !strings.Contains(stdout, "proxy: http://agent:xxxxx"+"@proxy.invalid:3128\n") ||
		!strings.Contains(stdout, "environment proxy: off\n") || strings.Contains(stdout+stderr, password) {
		t.Fatalf("set proxy: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, _, stderr := run("--proxy-exceptions", ".intern.invalid"); code != exitOK {
		t.Fatalf("set exceptions alone: exit %d, stderr %q", code, stderr)
	}
	if got := storedSettings(t, dir); got.Proxy != address || got.ProxyExceptions != ".intern.invalid" {
		t.Fatal("the proxy or its exceptions were not stored")
	}
	for _, args := range [][]string{
		{"--environment-proxy"}, {"--proxy", "ftp://proxy.invalid"}, {"--proxy", address + "/path"},
		{"--proxy", "http://agent:xxxxx" + "@proxy.invalid"}, {"--proxy", "agent:" + password + "@proxy.invalid"},
	} {
		code, stdout, stderr := run(args...)
		if code != exitUsage || strings.Contains(stdout+stderr, password) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want usage without the password", args[0], code, stdout, stderr)
		}
	}
}

// Removing the proxy removes its exceptions, and the environment proxy is allowed and blocked again.
func TestVaultSettingsProxyFlagsSwitchToTheEnvironment(t *testing.T) {
	dir, run := proxySettingsRun(t, "windows")
	address, _ := proxyAddress()
	if code, _, stderr := run("--proxy", address, "--proxy-exceptions", "a.invalid"); code != exitOK {
		t.Fatalf("set proxy: exit %d, stderr %q", code, stderr)
	}
	code, stdout, stderr := run("--proxy", "", "--environment-proxy")
	if code != exitOK || !strings.Contains(stdout, "proxy: none\nproxy exceptions: none\nenvironment proxy: on (") {
		t.Fatalf("switch to the environment proxy: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, _, stderr := run("--environment-proxy=false"); code != exitOK || storedSettings(t, dir).EnvironmentProxy {
		t.Fatalf("protection on again: exit %d, stderr %q", code, stderr)
	}
	if code, _, _ := run("--proxy-exceptions", "x.invalid"); code != exitUsage {
		t.Errorf("exceptions without a proxy: exit %d, want usage", code)
	}
}

// Linux has no proxy settings: the flags are refused and hidden, no line is shown, and a stored value survives
// the change of another setting.
func TestVaultSettingsProxyFlagsOnLinux(t *testing.T) {
	dir, run := proxySettingsRun(t, "windows")
	address, password := proxyAddress()
	if code, _, stderr := run("--proxy", address); code != exitOK {
		t.Fatalf("set proxy: exit %d, stderr %q", code, stderr)
	}

	withVaultProxyOS(t, "linux")
	for _, arg := range []string{"--proxy=", "--proxy-exceptions=a.invalid", "--environment-proxy"} {
		code, stdout, stderr := run(arg)
		if code != exitUsage || stdout != "" || !strings.Contains(stderr, "only on macOS and Windows") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want usage", arg, code, stdout, stderr)
		}
	}
	code, stdout, stderr := run("--retention-days", "7")
	if code != exitOK || strings.Contains(stdout, "proxy") || strings.Contains(stdout+stderr, password) {
		t.Fatalf("another setting: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got := storedSettings(t, dir); got.Proxy != address || got.RetentionDays != 7 {
		t.Error("the stored proxy did not survive")
	}
	if _, help, _ := run("--help"); strings.Contains(help, "--proxy") {
		t.Errorf("the help on Linux names the proxy flags:\n%s", help)
	}
}

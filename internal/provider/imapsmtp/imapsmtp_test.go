package imapsmtp

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

const mailbox = "box@example.com"

var testService = &Service{Name: "Example Mail", IMAP: Server{Host: "imap.example.com", Port: 993},
	SMTP: Server{Host: "smtp.example.com", Port: 587, Encryption: StartTLS}}

func parseScope(values []string) (scope, error) { return testService.parseScopeExcluding(values, nil) }

func parseScopeExcluding(values, excludes []string) (scope, error) {
	return testService.parseScopeExcluding(values, excludes)
}

func TestServiceParameters(t *testing.T) {
	if got := testService.IMAP.Addr(); got != "imap.example.com:993" {
		t.Errorf("Addr() = %q", got)
	}
	if got := testService.login(mailbox); got != mailbox {
		t.Errorf("login() = %q, want the mailbox address", got)
	}
	if got := (&Service{Login: "box"}).login(mailbox); got != "box" {
		t.Errorf("login() = %q, want the login name of the service", got)
	}
	for name, want := range map[string]string{"Example Mail": "an Example Mail", "Mail": "a Mail"} {
		if got := (&Service{Name: name}).withArticle(); got != want {
			t.Errorf("withArticle() = %q, want %q", got, want)
		}
	}
}

func classOf(err error) provider.Class {
	var providerErr *provider.Error
	if errors.As(err, &providerErr) {
		return providerErr.Class
	}
	return ""
}

func isInvalidRequest(err error) bool {
	var invalid *provider.InvalidRequestError
	return errors.As(err, &invalid)
}

func TestCleanBoundsAndSanitisesStrings(t *testing.T) {
	got := clean("a\x00b\tc\nd e\xffz", 100)
	if strings.ContainsAny(got, "\x00\t\n ") || !strings.Contains(got, "a b c d e") {
		t.Errorf("clean() = %q", got)
	}
	if got := clean(strings.Repeat("é", 500), 10); len([]rune(got)) != 10 {
		t.Errorf("clean() kept %d runes, want 10", len([]rune(got)))
	}
}

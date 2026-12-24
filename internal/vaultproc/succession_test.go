package vaultproc

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

func boundCall(credential string) *CallSecrets {
	return &CallSecrets{scope: &vault.Scope{Connection: "c-" + credential, Credential: credential}}
}

func mailDocument() *document {
	return documentOf(map[string]map[string]string{"mail": {config.RoleRefreshToken: "synthetic-old"},
		"other": {config.RoleClientID: "synthetic-other"}}, vault.Bindings{})
}

func keptToken(t *testing.T, s *succession, call *CallSecrets) (token string) {
	t.Helper()
	done(t, s.reading(call, func(d *document) error {
		if d.Secrets["other"] != nil {
			t.Error("the call kept a credential its connection does not read")
		}
		token = string(d.Secrets["mail"][config.RoleRefreshToken])
		return nil
	}))
	return token
}

func wantBusy(t *testing.T, s *succession, name string, want bool, when string) {
	t.Helper()
	if busy, err := s.busy(name); busy != want || err != nil {
		t.Errorf("busy(%q) %s = %t, %v, want %t", name, when, busy, err, want)
	}
}

// The successor renews a credential only once no call here can renew it any more, and after that none does.
func TestARenewalBelongsToOneProcess(t *testing.T) {
	s := newSuccession()
	late, call := boundCall("other"), boundCall("mail")
	s.enter(late)
	s.enter(call)
	s.take(call, mailDocument(), "mail")
	wantBusy(t, s, "unrelated", true, "while a call has no secrets yet")
	s.take(late, mailDocument(), "other")
	wantBusy(t, s, "unrelated", false, "with no call of it")
	wantBusy(t, s, "mail", true, "while its call has no access token")

	call.process = &process{succession: s}
	call.HasToken()
	wantBusy(t, s, "mail", false, "once its call has an access token")
	s.mu.Lock()
	claimed := s.claimed("mail")
	s.mu.Unlock()
	if claimed {
		t.Error("a call renews the credential after the successor was told that none does")
	}
	s.leave(call)
	s.leave(late)
}

// A call that takes its secrets only after the handover finds them, and nothing of the vault stays once each has its
// own part. A refresh token that rotates replaces the one every call kept.
func TestCallsKeepTheirPartOfTheVault(t *testing.T) {
	s := newSuccession()
	early, late := boundCall("mail"), boundCall("mail")
	s.enter(early)
	s.enter(late)
	s.take(early, mailDocument(), "mail")
	s.whole = mailDocument()
	s.replaced("mail", "synthetic-new")
	s.handedOver()
	if s.whole == nil {
		t.Fatal("the vault is gone although a call still needs its secrets")
	}
	if !s.take(late, nil, "mail") || s.whole != nil {
		t.Errorf("the late call found no secrets, or the vault stays after it")
	}
	for name, call := range map[string]*CallSecrets{"early": early, "late": late} {
		if got := keptToken(t, s, call); got != "synthetic-new" {
			t.Errorf("the %s call kept %q, want the rotated token", name, got)
		}
	}
	never := boundCall("mail")
	s.enter(never)
	if s.take(never, nil, "mail") {
		t.Error("a call took secrets although nothing of the vault is left")
	}

	// Another writer stored a token first, so only the successor knows the one to redeem.
	s.endRenewals("mail")
	s.mu.Lock()
	if s.claimed("mail") {
		t.Error("a call renews the credential although it does not know the token to redeem")
	}
	s.mu.Unlock()
	s.leave(early)
	s.leave(late)
	s.leave(never)
	wantBusy(t, s, "mail", false, "after its calls")
	if len(s.calls) != 0 {
		t.Errorf("%d calls are left", len(s.calls))
	}
}

// The end an update sets a call leaves the redemption of a refresh token alone, every other end does not.
func TestARenewalOutlivesOnlyAnUpdate(t *testing.T) {
	for cause, outlives := range map[error]bool{ErrUpdatedDuringCall: true, ErrNotRunning: false, context.Canceled: false} {
		limited, stop := context.WithTimeout(context.Background(), time.Hour)
		ctx, cancel := context.WithCancelCause(limited)
		lasting, end := outliveUpdate(ctx)
		cancel(cause)
		select {
		case <-lasting.Done():
			if outlives {
				t.Errorf("%v ended the renewal", cause)
			}
		case <-time.After(100 * time.Millisecond):
			if !outlives {
				t.Errorf("%v did not end the renewal", cause)
			}
		}
		if limit, ok := lasting.Deadline(); !ok || time.Until(limit) > time.Hour {
			t.Errorf("the renewal has the limit %v, want that of the call", limit)
		}
		end()
		stop()
	}
}

// The code that ends a call says whether an update ended it, whether it ran and what became of its log entry.
func TestTheEndOfACallNamesAnUpdate(t *testing.T) {
	for _, status := range []string{"", codeLogFailed, codeExpiredLeft, codeCallNotRun} {
		err := callEndUpdated(status)
		var code *kitvaultproc.Error
		if !errors.As(err, &code) || !endedByUpdate(fmt.Errorf("told: %w", err)) {
			t.Fatalf("callEndUpdated(%q) = %v", status, err)
		}
		if locked, read := readCallEnd(code.Code); locked || read != status || len(code.Code) > 64 {
			t.Errorf("readCallEnd(%q) = %t, %q, want %q", code.Code, locked, read, status)
		}
		if endedByUpdate(callEnd(true, status)) || status != "" && endedByUpdate(callEnd(false, status)) {
			t.Errorf("the end %q without an update names one", status)
		}
	}
	if cause := notRunCause(callEndUpdated(codeCallNotRun)); !errors.Is(cause, ErrUpdatedBeforeCall) {
		t.Errorf("notRunCause() = %v, want ErrUpdatedBeforeCall", cause)
	}
}

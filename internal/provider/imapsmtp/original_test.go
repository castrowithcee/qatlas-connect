package imapsmtp

import (
	"errors"
	"net/textproto"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

func originalOf(t *testing.T, err error) *provider.Original {
	t.Helper()
	var pe *provider.Error
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v, want a provider error", err)
	}
	return pe.Original
}

func wantEntry(t *testing.T, err error, want provider.OriginalEntry) {
	t.Helper()
	o := originalOf(t, err)
	if o == nil || o.Status != 0 || len(o.Entries) != 1 || o.Entries[0] != want {
		t.Fatalf("original = %+v, want one entry %+v with status 0", o, want)
	}
	if strings.Contains(err.Error(), "SERVER-TEXT-CANARY") {
		t.Errorf("Error() = %q carries the server text", err.Error())
	}
}

func TestIMAPFailureKeepsTheServerAnswer(t *testing.T) {
	no := &imap.Error{Type: imap.StatusResponseTypeNo, Code: imap.ResponseCodeNonExistent, Text: "SERVER-TEXT-CANARY no such folder"}
	err := testService.failure("op", no)
	if classOf(err) != provider.ClassNotFound {
		t.Fatalf("class = %q", classOf(err))
	}
	wantEntry(t, err, provider.OriginalEntry{Type: "NO", Code: "NONEXISTENT", Message: no.Text})

	// A new message with a suffix keeps the original.
	wantEntry(t, testService.withSuffix("op", no, " suffix"), provider.OriginalEntry{Type: "NO", Code: "NONEXISTENT", Message: no.Text})
	wantEntry(t, testService.changeFailure("op", no, " suffix"), provider.OriginalEntry{Type: "NO", Code: "NONEXISTENT", Message: no.Text})

	bye := &imap.Error{Type: imap.StatusResponseTypeBye, Text: "SERVER-TEXT-CANARY bye"}
	wantEntry(t, testService.changeFailure("op", bye, " suffix"), provider.OriginalEntry{Type: "BYE", Message: bye.Text})
}

func TestIMAPLoginFailureKeepsTheServerAnswer(t *testing.T) {
	bad := &imap.Error{Type: imap.StatusResponseTypeNo, Code: imap.ResponseCodeAuthenticationFailed, Text: "SERVER-TEXT-CANARY bad login"}
	err := testService.loginFailure("op", bad)
	if classOf(err) != provider.ClassAuth {
		t.Fatalf("class = %q", classOf(err))
	}
	wantEntry(t, err, provider.OriginalEntry{Type: "NO", Code: "AUTHENTICATIONFAILED", Message: bad.Text})
	bye := &imap.Error{Type: imap.StatusResponseTypeBye, Text: "SERVER-TEXT-CANARY bye"}
	wantEntry(t, testService.loginFailure("op", bye), provider.OriginalEntry{Type: "BYE", Message: bye.Text})
}

func TestTransportFailureHasNoOriginal(t *testing.T) {
	if o := originalOf(t, testService.failure("op", errors.New("boom"))); o != nil {
		t.Errorf("original = %+v, want nil", o)
	}
	if o := originalOf(t, testService.smtpFailure("op", errors.New("boom"), "x", "")); o != nil {
		t.Errorf("original = %+v, want nil", o)
	}
}

func TestSMTPFailureKeepsTheServerReply(t *testing.T) {
	reply := &textproto.Error{Code: 535, Msg: "5.7.8 SERVER-TEXT-CANARY authentication failed"}
	err := testService.smtpFailure("op", reply, "the login", " suffix")
	if classOf(err) != provider.ClassAuth {
		t.Fatalf("class = %q", classOf(err))
	}
	wantEntry(t, err, provider.OriginalEntry{Code: "535", Message: reply.Msg})
}

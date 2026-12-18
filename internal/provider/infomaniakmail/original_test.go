package infomaniakmail

import (
	"errors"
	"strings"
	"testing"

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

func TestSMTPRefusalsKeepTheServerReply(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config func(*smtpServer)
		want   provider.OriginalEntry
	}{
		{"recipient", func(s *smtpServer) { s.rejectRcpt = "bad@example.net" },
			provider.OriginalEntry{Code: "550", Message: "5.1.1 SERVER-TEXT-CANARY no such user"}},
		{"end of data", func(s *smtpServer) { s.dataReply = "554 5.7.1 SERVER-TEXT-CANARY spam" },
			provider.OriginalEntry{Code: "554", Message: "5.7.1 SERVER-TEXT-CANARY spam"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := sendEnvironment(t, t.TempDir())
			newSMTPServer(t, true, tc.config)
			_, err := e.confirmed("infomaniak.mail.messages.send", "send", `{"to":["a@example.net","bad@example.net"]}`)
			wantEntry(t, err, tc.want)
		})
	}
}

package imapsmtp

import (
	"net"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2/imapclient"
)

func TestTreeTargetValidation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		targets []string
		wantErr bool
	}{
		{"tree", []string{"folder/Kunde/*"}, false},
		{"tree of a path", []string{"folder/Kunde/Alt/*"}, false},
		{"tree and exact together", []string{"folder/Kunde", "folder/Kunde/*", "folder/Archive"}, false},
		{"all folders", []string{"folder/*"}, true},
		{"empty name", []string{"folder//*"}, true},
		{"wildcard in name", []string{"folder/A*"}, true},
		{"wildcard in middle", []string{"folder/A/*/*"}, true},
		{"percent", []string{"folder/A%/*"}, true},
		{"duplicate", []string{"folder/Kunde/*", "folder/Kunde/*"}, true},
	} {
		_, err := parseScope(append([]string{"mailbox/box@example.com"}, tc.targets...))
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: err = %v, wantErr %t", tc.name, err, tc.wantErr)
		}
		if err != nil && strings.Contains(err.Error(), "Kunde") {
			t.Errorf("%s: error %q quotes a configured value", tc.name, err)
		}
	}
}

// The meaning of both folder forms, as a target and as an exclusion, with the server's delimiter.
func TestFolderFormMeaning(t *testing.T) {
	names := []string{"A", "A/B", "A/B/C", "B", "AB"}
	for _, tc := range []struct {
		name              string
		targets, excludes []string
		want              []bool // per name
	}{
		{"target folder/A", []string{"folder/A"}, nil, []bool{true, true, true, false, false}},
		{"target folder/A/*", []string{"folder/A/*"}, nil, []bool{false, true, true, false, false}},
		{"exclusion folder/A", nil, []string{"folder/A"}, []bool{false, false, false, true, true}},
		{"exclusion folder/A/*", nil, []string{"folder/A/*"}, []bool{true, false, false, true, true}},
		{"exactly A", []string{"folder/A"}, []string{"folder/A/*"}, []bool{true, false, false, false, false}},
		{"target folder/A/B", []string{"folder/A/B"}, nil, []bool{false, true, true, false, false}},
		{"subfolders of A without A/B", []string{"folder/A/*"}, []string{"folder/A/B"}, []bool{false, false, false, false, false}},
	} {
		bound, err := parseScopeExcluding(append([]string{"mailbox/box@example.com"}, tc.targets...), tc.excludes)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		for i, name := range names {
			if got := bound.allowsFolderDelim(name, "/"); got != tc.want[i] {
				t.Errorf("%s: %q = %t, want %t", tc.name, name, got, tc.want[i])
			}
			// The check without network access never refuses what the final check admits.
			if tc.want[i] && !bound.allowsFolder(name) {
				t.Errorf("%s: %q refused before login", tc.name, name)
			}
		}
	}
}

func TestFolderFormsWithOtherDelimiters(t *testing.T) {
	scopeOf := func(targets, excludes []string) scope {
		bound, err := parseScopeExcluding(append([]string{"mailbox/box@example.com"}, targets...), excludes)
		if err != nil {
			t.Fatal(err)
		}
		return bound
	}
	// A flat hierarchy has no subfolders: a folder/PATH is exactly its folder, a folder/PATH/* reaches nothing.
	for _, tc := range []struct {
		bound scope
		name  string
		want  bool
	}{
		{scopeOf([]string{"folder/A"}, nil), "A", true},
		{scopeOf([]string{"folder/A"}, nil), "A/B", false},
		{scopeOf([]string{"folder/A/*"}, nil), "A/B", false},
		{scopeOf(nil, []string{"folder/A"}), "A/B", true},
		{scopeOf(nil, []string{"folder/A/*"}), "A/B", true},
	} {
		if got := tc.bound.allowsFolderDelim(tc.name, ""); got != tc.want {
			t.Errorf("flat %+v: %q = %t, want %t", tc.bound, tc.name, got, tc.want)
		}
	}
	// The delimiter decides: a dot hierarchy does not take a slash name as a subfolder.
	bound := scopeOf([]string{"folder/A"}, nil)
	if bound.allowsFolderDelim("A/B", ".") || !bound.allowsFolderDelim("A.B", ".") || bound.allowsFolderDelim("A.", ".") {
		t.Error("the server's delimiter must decide what a subfolder is")
	}
	// INBOX is case-insensitive as a name. Below it a target compares exactly, an exclusion in any case.
	inbox := scopeOf([]string{"folder/inbox"}, nil)
	for name, want := range map[string]bool{"INBOX": true, "Inbox": true, "INBOX/Sub": true, "Inbox/Sub": false} {
		if got := inbox.allowsFolderDelim(name, "/"); got != want {
			t.Errorf("target INBOX: %q = %t, want %t", name, got, want)
		}
	}
	excluded := scopeOf(nil, []string{"folder/INBOX"})
	for _, name := range []string{"INBOX", "inbox", "INBOX/Sub", "inbox/Sub"} {
		if excluded.allowsFolderDelim(name, "/") {
			t.Errorf("exclusion INBOX: %q admitted", name)
		}
	}
}

func TestFolderOKFailsClosed(t *testing.T) {
	bound, _ := parseScope([]string{"mailbox/box@example.com", "folder/Kunde"})
	// A server without a delimiter admits only the target itself, with no further question.
	flat := &session{service: testService, scope: bound, delimKnown: true}
	if err := flat.folderOK("op", "Kunde"); err != nil {
		t.Errorf("target: %v", err)
	}
	if err := flat.folderOK("op", "Kunde/A"); !isInvalidRequest(err) {
		t.Errorf("flat hierarchy subfolder: %v, want a refusal", err)
	}
	// A failing question refuses, and the error does not name the folder.
	server, client := net.Pipe()
	_ = server.Close()
	broken := &session{service: testService, scope: bound, client: imapclient.New(client, nil)}
	err := broken.folderOK("op", "KundeSecret/A")
	if err == nil || strings.Contains(err.Error(), "KundeSecret") {
		t.Errorf("failed LIST: err = %v, want a refusal without the folder name", err)
	}
}

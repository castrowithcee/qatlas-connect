package imapsmtp

import (
	"net"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2/imapclient"
)

// The scope fails closed on its own, without the core validation.
func TestExcludeParsingFailsClosed(t *testing.T) {
	base := []string{"mailbox/box@example.com", "folder/Target", "folder/Tree/*", "sender/t@example.net"}
	for name, tc := range map[string]struct {
		exclude []string
		valid   bool
	}{
		"folder":               {[]string{"folder/Spam"}, true},
		"tree":                 {[]string{"folder/Spam/*"}, true},
		"sender":               {[]string{"sender/s@example.net"}, true},
		"folder, tree":         {[]string{"folder/Spam", "folder/Spam/*"}, true},
		"mailbox":              {[]string{"mailbox/other@example.net"}, false},
		"own mailbox":          {[]string{"mailbox/box@example.com"}, false},
		"empty":                {[]string{""}, false},
		"unknown kind":         {[]string{"label/x"}, false},
		"all folders":          {[]string{"folder/*"}, false},
		"percent":              {[]string{"folder/A%"}, false},
		"bad sender":           {[]string{"sender/everyone"}, false},
		"duplicate":            {[]string{"folder/Spam", "folder/Spam"}, false},
		"INBOX twice":          {[]string{"folder/INBOX", "folder/inbox"}, false},
		"folder equals target": {[]string{"folder/Target"}, false},
		"tree equals target":   {[]string{"folder/Tree/*"}, false},
		"sender equals target": {[]string{"sender/" + capitalized("t@example.net")}, false},
	} {
		_, err := parseScopeExcluding(base, tc.exclude)
		if (err == nil) != tc.valid {
			t.Errorf("%s: err = %v, valid %t", name, err, tc.valid)
		}
		if err != nil {
			for _, value := range tc.exclude {
				if _, rest, ok := strings.Cut(value, "/"); ok && len(rest) > 3 && strings.Contains(err.Error(), rest) {
					t.Errorf("%s: error %q quotes the configured value", name, err)
				}
			}
		}
	}
}

func TestExcludeScopeRules(t *testing.T) {
	bound, err := parseScopeExcluding([]string{"mailbox/box@example.com"},
		[]string{"folder/inbox", "folder/Kunde/A/*", "folder/Plain", "sender/" + capitalized("spam@example.org")})
	if err != nil {
		t.Fatal(err)
	}
	// Before login only the names a folder/PATH exclusion itself carries are known; a longer name is decided
	// with the delimiter.
	for name, want := range map[string]bool{"INBOX": false, "Inbox": false, "Kunde": true, "Kunde/A": true,
		"Plain": false, "Plain/Sub": true, "Other": true} {
		if got := bound.allowsFolder(name); got != want {
			t.Errorf("allowsFolder(%q) = %t, want %t", name, got, want)
		}
	}
	for _, tc := range []struct {
		name, delim string
		want        bool
	}{
		{"Kunde", "/", true}, {"Kunde/A", "/", true}, {"Kunde/A/B", "/", false}, {"Kunde/AB", "/", true},
		{"Kunde/A/B", "", true}, {"Kunde.A.B", ".", true}, {"Kunde/A/B", ".", true}, {"Kunde.A.B", "/", true},
		{"Plain", "/", false}, {"Plain/Sub", "/", false}, {"Plain/Sub", "", true}, {"Plainer", "/", true},
		{"INBOX", "/", false}, {"Inbox/Sub", "/", false},
	} {
		if got := bound.allowsFolderDelim(tc.name, tc.delim); got != tc.want {
			t.Errorf("allowsFolderDelim(%q, %q) = %t, want %t", tc.name, tc.delim, got, tc.want)
		}
	}
	for address, want := range map[string]bool{"spam@example.org": false, strings.ToUpper("spam@example.org"): false,
		"other@example.org": true, "box@example.com": true} {
		if got := bound.allowsSender(address); got != want {
			t.Errorf("allowsSender(%q) = %t, want %t", address, got, want)
		}
	}
	// An exclusion narrows a target list too, and the mailbox itself can be excluded as a sender.
	narrow, _ := parseScopeExcluding([]string{"mailbox/box@example.com", "folder/Kunde", "sender/a@example.net"},
		[]string{"folder/Kunde/A", "sender/box@example.com"})
	if !narrow.allowsFolderDelim("Kunde", "/") || !narrow.allowsFolderDelim("Kunde/B", "/") ||
		narrow.allowsFolderDelim("Kunde/A", "/") || narrow.allowsFolderDelim("Kunde/A/B", "/") ||
		!narrow.allowsSender("a@example.net") || narrow.allowsSender("box@example.com") {
		t.Errorf("narrowed scope = %+v", narrow)
	}
}

// The in-memory server reports no children attributes, so the refresh is checked on the listing itself.
func TestRefreshChildrenUsesOnlyVisibleFolders(t *testing.T) {
	folder := func(name string, attrs ...string) Folder {
		return Folder{Name: name, Delimiter: "/", Attributes: attrs}
	}
	byName := map[string]Folder{
		"Kunde":   folder("Kunde", `\HasChildren`),
		"Kunden":  folder("Kunden", `\HasChildren`, `\Sent`),
		"Archive": folder("Archive", `\HasNoChildren`),
		"INBOX":   folder("INBOX", `\HasNoChildren`),
		"Plain":   folder("Plain", `\Drafts`),
		"Flat":    {Name: "Flat", Attributes: []string{`\HasChildren`}},
	}
	byName["Archive/Sub"] = folder("Archive/Sub")
	byName["Kunde/B"] = folder("Kunde/B")
	refreshChildren(byName)
	want := map[string]string{"Kunde": `\HasChildren`, "Kunden": `\HasNoChildren,\Sent`,
		"Archive": `\HasChildren`, "INBOX": `\HasNoChildren`, "Plain": `\Drafts`, "Flat": `\HasNoChildren`}
	for name, attrs := range want {
		if got := strings.Join(byName[name].Attributes, ","); got != attrs {
			t.Errorf("%s attributes = %s, want %s", name, got, attrs)
		}
	}
}

func TestExcludeFolderOKFailsClosed(t *testing.T) {
	bound, _ := parseScopeExcluding([]string{"mailbox/box@example.com"}, []string{"folder/Kunde/*"})
	flat := &session{service: testService, scope: bound, delimKnown: true}
	if err := flat.folderOK("op", "Kunde/A"); err != nil {
		t.Errorf("flat hierarchy: %v, want admitted (no subfolders)", err)
	}
	if err := (&session{service: testService, scope: bound}).folderOK("op", "Kunde"); err != nil {
		t.Errorf("the folder itself: %v, want admitted without a question", err)
	}
	if err := (&session{service: testService, scope: bound, delimKnown: true, delim: "/"}).folderOK("op", "Kunde/A"); !isInvalidRequest(err) {
		t.Errorf("subfolder: %v, want a refusal", err)
	}
	server, client := net.Pipe()
	_ = server.Close()
	broken := &session{service: testService, scope: bound, client: imapclient.New(client, nil)}
	err := broken.folderOK("op", "KundeSecret/A")
	if err == nil || strings.Contains(err.Error(), "KundeSecret") {
		t.Errorf("failed LIST: err = %v, want a refusal without the folder name", err)
	}
}

// capitalized upper-cases the first letter of the local part and of every domain label, so a test can spell an
// address in mixed case.
func capitalized(address string) string {
	out := []byte(address)
	for i := range out {
		if i == 0 || out[i-1] == '@' || out[i-1] == '.' {
			out[i] = strings.ToUpper(string(out[i]))[0]
		}
	}
	return string(out)
}

package imapsmtp

import (
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

func TestFolderEntriesDelimiters(t *testing.T) {
	folders := []Folder{
		{Name: "INBOX", Delimiter: "."},
		{Name: "Kunden", Delimiter: "."},
		{Name: "Kunden.A", Delimiter: "."},
		{Name: "Solo", Delimiter: ".", Attributes: []string{`\HasNoChildren`}},
		{Name: "Marked", Delimiter: ".", Attributes: []string{`\HasChildren`}},
		{Name: "Dotted.Name"},
		{Name: "Kunde"},
		{Name: "Kunde2", Delimiter: "."},
		{Name: "bad*name", Delimiter: "."},
	}
	got := map[string]config.TargetEntry{}
	var order []string
	for _, entry := range folderEntries(folders) {
		got[entry.Target] = entry
		order = append(order, entry.Target)
	}
	wantOrder := []string{"folder/INBOX", "folder/Kunden", "folder/Kunden/*", "folder/Kunden.A", "folder/Solo",
		"folder/Marked", "folder/Marked/*", "folder/Dotted.Name", "folder/Kunde", "folder/Kunde2"}
	if !reflect.DeepEqual(order, wantOrder) {
		t.Fatalf("targets = %q, want %q", order, wantOrder)
	}
	if e := got["folder/Kunden.A"]; e.Name != "A" || e.Path != "/Kunden" {
		t.Errorf("dot delimiter entry = %+v", e)
	}
	// A flat hierarchy (NIL delimiter) keeps the whole name and offers no subfolders, even for a dotted name.
	if e := got["folder/Dotted.Name"]; e.Name != "Dotted.Name" || e.Path != "/" {
		t.Errorf("NIL delimiter entry = %+v", e)
	}
	if _, ok := got["folder/Kunde/*"]; ok {
		t.Error("a folder without a delimiter got a subfolder entry")
	}
	if e := got["folder/Kunden"]; e.Name != "Kunden (with subfolders)" {
		t.Errorf("folder entry = %+v", e)
	}
	if e := got["folder/Kunden/*"]; e.Name != "Kunden (subfolders only)" {
		t.Errorf("subfolders entry = %+v", e)
	}
	if e := got["folder/Solo"]; e.Name != "Solo" {
		t.Errorf("folder without subfolders = %+v", e)
	}
	// The slash is no delimiter of its own when the server uses another one.
	slashed := folderEntries([]Folder{{Name: "a/b", Delimiter: "."}})
	if len(slashed) != 1 || slashed[0].Name != "a/b" || slashed[0].Path != "/" {
		t.Errorf("slash under a dot delimiter = %+v", slashed)
	}
}

// A folder with subfolders offers both forms, whatever the hierarchy delimiter.
func TestFolderEntriesNameBothForms(t *testing.T) {
	for _, delim := range []string{"/", "."} {
		folders := []Folder{
			{Name: "INBOX", Delimiter: delim},
			{Name: "Kunden", Delimiter: delim},
			{Name: "Kunden" + delim + "A", Delimiter: delim},
			{Name: "Kunden" + delim + "A" + delim + "2026", Delimiter: delim},
		}
		var got []string
		for _, entry := range folderEntries(folders) {
			got = append(got, entry.Target)
		}
		want := []string{"folder/INBOX", "folder/Kunden", "folder/Kunden/*", "folder/Kunden" + delim + "A",
			"folder/Kunden" + delim + "A/*", "folder/Kunden" + delim + "A" + delim + "2026"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("delimiter %q: targets = %q, want %q", delim, got, want)
		}
	}
}

package imapsmtp

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
)

func part(single imap.BodyStructureSinglePart) Attachment {
	single.Type, single.Subtype = "application", "octet-stream"
	return attachmentOf(mimePart{path: []int{1}, single: &single})
}

func TestAttachmentMembersAreCleanedAndBounded(t *testing.T) {
	languages := []string{}
	for i := 0; i < 10; i++ {
		languages = append(languages, "l"+strconv.Itoa(i)+strings.Repeat("x", 40))
	}
	a := part(imap.BodyStructureSinglePart{
		ID: "<a\x00b>" + strings.Repeat("i", 300), Description: "d\r\nesc" + strings.Repeat("d", 300),
		Encoding: strings.Repeat("e", 40),
		Extended: &imap.BodyStructureSinglePartExt{
			Disposition: &imap.BodyStructureDisposition{Value: "att\x01" + strings.Repeat("a", 40)},
			Language:    languages,
		},
	})
	if len(a.ContentID) != 256 || len(a.Description) != 256 || len(a.Encoding) != 32 || len(a.Disposition) != 32 ||
		strings.ContainsAny(a.ContentID+a.Description+a.Disposition, "\x00\x01\r\n") ||
		len(a.Language) != 8 || len(a.Language[0]) != 32 {
		t.Errorf("attachment = %+v", a)
	}
	// Bounds are bytes, never a split character.
	if got := cleanBytes(strings.Repeat("ä", 20), 31); got != strings.Repeat("ä", 15) {
		t.Errorf("cleanBytes = %q", got)
	}
}

func TestLocationWithAccessValuesOrUnparsableIsLeftOut(t *testing.T) {
	for location, want := range map[string]string{
		"https://example.net/a/b.png":   "https://example.net/a/b.png",
		"images/logo.png":               "images/logo.png",
		"https://example.net/a?token=1": "",
		"https://example.net/a?":        "",
		"https://user:pw@example.net/a": "",
		"https://token@example.net/a":   "",
		"https://example.net/a#frag":    "",
		"https://example.net/a#":        "",
		"https://exa\x7fmple.net/":      "",
		"http://[::1/":                  "",
		"%zz":                           "",
		"  ":                            "",
		"":                              "",
		"https://example.net/" + strings.Repeat("p", 2000): "https://example.net/" + strings.Repeat("p", 1004),
	} {
		a := part(imap.BodyStructureSinglePart{Extended: &imap.BodyStructureSinglePartExt{Location: location}})
		if a.Location != want {
			t.Errorf("location %.40q = %.60q, want %.60q", location, a.Location, want)
		}
	}
}

func TestParametersBeyondTheBoundsAreLeftOutAndMarked(t *testing.T) {
	many := map[string]string{}
	for i := 0; i < 17; i++ {
		many["k"+strconv.Itoa(i)] = "v"
	}
	for name, params := range map[string]map[string]string{
		"17 entries": many, "long key": {strings.Repeat("k", 65): "v"}, "long value": {"k": strings.Repeat("v", 257)},
	} {
		a := part(imap.BodyStructureSinglePart{Params: params})
		if a.Parameters != nil || !a.ParametersTruncated {
			t.Errorf("%s: parameters = %v, truncated %t", name, a.Parameters, a.ParametersTruncated)
		}
	}
	delete(many, "k16")
	edge := map[string]string{strings.Repeat("k", 64): strings.Repeat("v", 256), "c\n": "a\x00b"}
	for k, v := range many {
		edge[k] = v
	}
	delete(edge, "k15")
	delete(edge, "k14")
	a := part(imap.BodyStructureSinglePart{Params: edge})
	if len(a.Parameters) != 16 || a.ParametersTruncated || a.Parameters["c "] != "a b" {
		t.Errorf("parameters at the bound = %v, truncated %t", a.Parameters, a.ParametersTruncated)
	}
	if a := part(imap.BodyStructureSinglePart{}); a.Parameters != nil || a.ParametersTruncated {
		t.Errorf("no parameters: %+v", a)
	}
}

func TestDecodeCharset(t *testing.T) {
	for charset, want := range map[string]string{
		"iso-8859-1": "é€\u0080", "windows-1252": "é€€", "iso-8859-15": "é€\u0080", "utf-8": "é€€", "x-unknown": "é€€",
	} {
		var in []byte
		switch charset {
		case "iso-8859-1":
			in = []byte{0xE9, 0xA4 - 0x80 + 0x80, 0x80}
			in = []byte{0xE9}
			want = "é"
		case "windows-1252":
			in = []byte{0xE9, 0x80}
			want = "é€"
		case "iso-8859-15":
			in = []byte{0xE9, 0xA4}
			want = "é€"
		default:
			in = []byte("é€")
			want = "é€"
			if charset == "x-unknown" {
				in = []byte{'a', 0xE9, 'b'}
				want = "a\xe9b"
			}
		}
		got := decodeCharset(in, charset)
		if charset == "x-unknown" {
			if cleaned, _ := cleanBody(got, 10); cleaned != "a�b" {
				t.Errorf("%s = %q", charset, cleaned)
			}
			continue
		}
		if got != want {
			t.Errorf("%s = %q, want %q", charset, got, want)
		}
	}
	if got := trimIncompleteRune([]byte("a\xc3")); string(got) != "a" {
		t.Errorf("trimIncompleteRune = %q", got)
	}
}

func TestCleanBodyKeepsLineBreaksAndTabs(t *testing.T) {
	if text, cut := cleanBody("a\x00b\r\nc d\te", 100); text != "a b\nc d\te" || cut {
		t.Errorf("cleanBody = %q, %t", text, cut)
	}
}

// An answer without the new members keeps the former output byte for byte.
func TestFormerOutputIsUnchangedWithoutNewMembers(t *testing.T) {
	envelope := &imap.Envelope{
		Date: time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC), Subject: "Hello",
		From: []imap.Address{{Name: "Alice", Mailbox: "alice", Host: "example.net"}},
		To:   []imap.Address{{Mailbox: "box", Host: "example.com"}},
	}
	message := messageOf(7, envelope, []imap.Flag{imap.FlagSeen}, 123, time.Time{})
	raw, err := json.Marshal(MessageContent{Folder: "INBOX", UIDValidity: 9, Message: message,
		Body: "text", BodyType: "text/plain", Attachments: []Attachment{
			attachmentOf(mimePart{path: []int{2}, single: &imap.BodyStructureSinglePart{Type: "application", Subtype: "pdf", Size: 5}}),
		}, AttachmentCount: 1})
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"folder":"INBOX","uidvalidity":9,"uid":7,"date":"2026-02-01T12:00:00Z",` +
		`"from":[{"name":"Alice","address":"alice@example.net"}],"to":[{"address":"box@example.com"}],` +
		`"subject":"Hello","flags":["\\Seen"],"size":123,"body":"text","body_type":"text/plain",` +
		`"body_truncated":false,"attachments":[{"part":"2","type":"application/pdf","size":5}],` +
		`"attachment_count":1,"attachments_truncated":false}`
	if string(raw) != want {
		t.Errorf("output =\n%s\nwant\n%s", raw, want)
	}
}

func TestEnvelopeTextIsCleanedAndMalformedIDsDropped(t *testing.T) {
	envelope := &imap.Envelope{
		Sender:    []imap.Address{{Name: "Eve\x00\n" + strings.Repeat("n", 300), Mailbox: "e\tve", Host: "example.net"}},
		InReplyTo: []string{"ok@example.net", "bad id@example.net", "<x>@y", ""},
	}
	m := messageOf(1, envelope, nil, 1, time.Time{})
	if len(m.Sender) != 1 || strings.ContainsAny(m.Sender[0].Name+m.Sender[0].Address, "\x00\n\t") ||
		len([]rune(m.Sender[0].Name)) != maxName {
		t.Errorf("sender = %+v", m.Sender)
	}
	if !reflect.DeepEqual(m.InReplyTo, []string{"<ok@example.net>"}) || m.InReplyToTruncated {
		t.Errorf("in_reply_to = %v", m.InReplyTo)
	}
}

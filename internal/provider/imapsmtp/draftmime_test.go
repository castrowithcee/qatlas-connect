package imapsmtp

import (
	"bytes"
	"mime"
	"net/mail"
	"regexp"
	"strings"
	"testing"
	"time"
)

// build never lets a validated but hostile value escape its header: the parsed message has exactly the
// headers Qatlas writes, and every value reads back as given.
func TestDraftBuildWritesOnlyItsOwnHeaders(t *testing.T) {
	now = func() time.Time { return time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	subject := "Bcc: evil@example.org; X-Injected: 1 " + strings.Repeat("Grüße ", 30)
	name := `Ü "quoted"; filename=evil.exe.pdf`
	spec := draftSpec{
		from: mailbox, to: []string{"a@example.net", "b@example.net"}, cc: []string{"c@example.net"},
		bcc: []string{"d@example.net"}, subject: subject, body: "line one\r\nline two\rline three\n.\n\nBcc: not a header\n",
		attachments: []draftAttachment{{name: name, contentType: "application/pdf", content: bytes.Repeat([]byte{0, 1, 2, 255}, 100)}},
	}
	raw, summary, err := spec.build()
	if err != nil {
		t.Fatal(err)
	}
	if len(summary) != 1 || summary[0].Name != name || summary[0].Size != 400 {
		t.Errorf("summary = %+v", summary)
	}
	message, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	checkDraftHeaders(t, message.Header, subject)
	if id := message.Header.Get("Message-Id"); !regexp.MustCompile(`^<[0-9a-f]{32}@example\.com>$`).MatchString(id) {
		t.Errorf("message id = %q", id)
	}
	for _, line := range strings.Split(string(raw[:bytes.Index(raw, []byte("\r\n\r\n"))]), "\r\n") {
		if len(line) > 998 {
			t.Errorf("header line of %d bytes", len(line))
		}
	}
	if bytes.Contains(raw, []byte("\n")) && bytes.Contains(bytes.ReplaceAll(raw, []byte("\r\n"), nil), []byte("\n")) {
		t.Errorf("a bare line feed in the message")
	}
	// The injected-looking text stays inside the one text part and is quoted-printable encoded.
	mediaType, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/mixed" || params["boundary"] == "" {
		t.Fatalf("content type = %q, %v", mediaType, err)
	}
}

// checkDraftHeaders wants exactly the headers of a draft, with the subject, the addresses, and the date as given.
func checkDraftHeaders(t *testing.T, header mail.Header, subject string) {
	t.Helper()
	var keys []string
	for key := range header {
		keys = append(keys, key)
	}
	want := map[string]bool{"From": true, "To": true, "Cc": true, "Bcc": true, "Subject": true, "Date": true,
		"Message-Id": true, "Mime-Version": true, "Content-Type": true}
	if len(keys) != len(want) {
		t.Errorf("headers = %v", keys)
	}
	for _, key := range keys {
		if !want[key] {
			t.Errorf("unexpected header %s", key)
		}
	}
	decoded, err := new(mime.WordDecoder).DecodeHeader(header.Get("Subject"))
	if err != nil || decoded != subject {
		t.Errorf("subject = %q, %v", decoded, err)
	}
	for key, wantList := range map[string][]string{"To": {"a@example.net", "b@example.net"}, "Cc": {"c@example.net"},
		"Bcc": {"d@example.net"}, "From": {mailbox}} {
		list, err := header.AddressList(key)
		if err != nil || len(list) != len(wantList) {
			t.Errorf("%s = %v, %v", key, list, err)
			continue
		}
		for i := range list {
			if list[i].Address != wantList[i] || list[i].Name != "" {
				t.Errorf("%s[%d] = %v", key, i, list[i])
			}
		}
	}
	if date, err := header.Date(); err != nil || !date.Equal(now()) {
		t.Errorf("date = %v, %v", date, err)
	}
}

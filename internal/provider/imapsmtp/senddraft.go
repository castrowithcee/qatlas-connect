package imapsmtp

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"net/textproto"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// draftHeaders are the only headers a draft may carry to be sent: the ones Qatlas writes itself. Any other
// header refuses the draft, so no header of a foreign draft reaches the wire.
var draftHeaders = map[string]bool{
	"From": true, "To": true, "Cc": true, "Bcc": true, "Subject": true, "Date": true, "Message-Id": true,
	"In-Reply-To": true, "References": true, "Mime-Version": true, "Content-Type": true,
	"Content-Transfer-Encoding": true,
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 || c == 0 {
			return false
		}
	}
	return true
}

// hasOnlyCRLF reports whether every CR is followed by an LF and every LF follows a CR.
func hasOnlyCRLF(b []byte) bool {
	pairs := bytes.Count(b, []byte("\r\n"))
	return bytes.Count(b, []byte("\r")) == pairs && bytes.Count(b, []byte("\n")) == pairs
}

// outgoingFromDraft checks a draft that was read from the drafts folder against the rules of messages.send and
// rebuilds it for sending: the headers are written again from the checked values, Bcc is dropped, Date is set
// to now, and the body is kept byte for byte after it has been checked. It refuses anything it cannot validate.
func (s scope) outgoingFromDraft(raw []byte) (*outgoing, error) {
	headers, body, err := splitDraft(raw)
	if err != nil {
		return nil, err
	}
	d := checkedDraft{from: s.mailbox, body: body}
	if err := d.readAddresses(s, headers); err != nil {
		return nil, err
	}
	if err := d.readSubject(headers); err != nil {
		return nil, err
	}
	if err := d.readIDs(headers); err != nil {
		return nil, err
	}
	if v := headers["Mime-Version"]; len(v) == 1 && strings.TrimSpace(v[0]) != "1.0" {
		return nil, rejectDraft("the MIME version is not 1.0")
	}
	if err := d.readContent(headers); err != nil {
		return nil, err
	}
	return &outgoing{raw: d.message(), from: s.mailbox, rcpts: recipientsOf(d.to, d.cc, d.bcc), messageID: d.id,
		attachments: d.attachments, draftKept: true}, nil
}

func rejectDraft(reason string) error { return invalidRequest("the draft cannot be sent: " + reason) }

// checkedDraft holds the validated parts of a draft that is about to be sent.
type checkedDraft struct {
	from                  string
	to, cc, bcc           []string
	subject               string
	id                    string
	inReplyTo, references []string
	contentType, encoding string
	body                  []byte
	attachments           []DraftAttachment
}

// splitDraft separates the headers of a draft from its body and refuses a header Qatlas does not write itself.
func splitDraft(raw []byte) (textproto.MIMEHeader, []byte, error) {
	end := bytes.Index(raw, []byte("\r\n\r\n"))
	if end < 0 {
		return nil, nil, rejectDraft("its header block is not in the expected form")
	}
	block, body := raw[:end+4], raw[end+4:]
	if !hasOnlyCRLF(block) || !utf8.Valid(block) {
		return nil, nil, rejectDraft("its header block is not in the expected form")
	}
	for _, c := range block {
		if (c < 0x20 && c != '\r' && c != '\n' && c != '\t') || c == 0x7f {
			return nil, nil, rejectDraft("a header holds a control character")
		}
	}
	headers, err := textproto.NewReader(bufio.NewReader(bytes.NewReader(block))).ReadMIMEHeader()
	if err != nil {
		return nil, nil, rejectDraft("its headers cannot be read")
	}
	for key, values := range headers {
		if !draftHeaders[key] || len(values) != 1 {
			return nil, nil, rejectDraft("it has a header that is unknown or repeated")
		}
	}
	return headers, body, nil
}

// draftAddresses reads the plain addresses of one address header.
func draftAddresses(headers textproto.MIMEHeader, key string) ([]string, bool) {
	if len(headers[key]) == 0 {
		return nil, true
	}
	list, err := mail.ParseAddressList(headers[key][0])
	if err != nil {
		return nil, false
	}
	out := make([]string, 0, len(list))
	for _, a := range list {
		if a.Name != "" || !validRecipient(a.Address) {
			return nil, false
		}
		out = append(out, a.Address)
	}
	return out, true
}

func (d *checkedDraft) readAddresses(s scope, headers textproto.MIMEHeader) error {
	from, ok1 := draftAddresses(headers, "From")
	to, ok2 := draftAddresses(headers, "To")
	cc, ok3 := draftAddresses(headers, "Cc")
	bcc, ok4 := draftAddresses(headers, "Bcc")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return rejectDraft("an address is not a plain email address")
	}
	if len(from) != 1 || !strings.EqualFold(from[0], s.mailbox) || !s.allowsSender(s.mailbox) {
		return rejectDraft("From is not the mailbox of this connection")
	}
	if err := checkRecipients(to, cc, bcc); err != nil {
		return rejectDraft("it needs 1 to 50 plain recipients in To, Cc, and Bcc together")
	}
	d.to, d.cc, d.bcc = to, cc, bcc
	return nil
}

func (d *checkedDraft) readSubject(headers textproto.MIMEHeader) error {
	if len(headers["Subject"]) != 1 {
		return nil
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(headers["Subject"][0])
	if err != nil || !validSubject(subject) {
		return rejectDraft("the subject is not valid")
	}
	d.subject = subject
	return nil
}

// draftIDs reads the Message-IDs of one reply header.
func draftIDs(headers textproto.MIMEHeader, key string) ([]string, bool) {
	if len(headers[key]) == 0 {
		return nil, true
	}
	ids := strings.Fields(headers[key][0])
	if len(ids) == 0 || len(ids) > maxReferences {
		return nil, false
	}
	for _, one := range ids {
		if !validMessageID(one) {
			return nil, false
		}
	}
	return ids, true
}

// readIDs reads the Message-ID, or generates one, and the reply headers.
func (d *checkedDraft) readIDs(headers textproto.MIMEHeader) error {
	if len(headers["Message-Id"]) == 1 {
		d.id = strings.TrimSpace(headers["Message-Id"][0])
		if !validMessageID(d.id) {
			return rejectDraft("the Message-ID is not valid")
		}
	} else {
		id, err := messageID(d.from)
		if err != nil {
			return provider.Fail("send draft", "no message ID could be generated")
		}
		d.id = id
	}
	inReplyTo, ok1 := draftIDs(headers, "In-Reply-To")
	references, ok2 := draftIDs(headers, "References")
	if !ok1 || !ok2 || len(inReplyTo) > 1 || (len(inReplyTo) == 0 && len(references) > 0) {
		return rejectDraft("the reply headers are not valid")
	}
	d.inReplyTo, d.references = inReplyTo, references
	return nil
}

// readContent checks the content headers and the structure of the body.
func (d *checkedDraft) readContent(headers textproto.MIMEHeader) error {
	if len(headers["Content-Type"]) == 1 {
		d.contentType = headers["Content-Type"][0]
	}
	if d.contentType == "" || !isASCII([]byte(d.contentType)) || !isASCII(d.body) {
		return rejectDraft("the content is not 7-bit text in a known structure")
	}
	if !hasOnlyCRLF(d.body) {
		return rejectDraft("the content has line endings other than CRLF; save the draft again in the mail client")
	}
	mediaType, params, err := mime.ParseMediaType(d.contentType)
	if err != nil {
		return rejectDraft("the content type is not valid")
	}
	if len(headers["Content-Transfer-Encoding"]) == 1 {
		d.encoding = strings.ToLower(strings.TrimSpace(headers["Content-Transfer-Encoding"][0]))
	}
	d.attachments = []DraftAttachment{}
	switch mediaType {
	case "text/plain":
		if !slices.Contains([]string{"", "7bit", "quoted-printable", "base64"}, d.encoding) {
			return rejectDraft("the transfer encoding is not supported")
		}
	case "multipart/mixed":
		if d.encoding != "" && d.encoding != "7bit" || params["boundary"] == "" {
			return rejectDraft("the multipart structure is not supported")
		}
		if d.attachments, err = checkParts(d.body, params["boundary"]); err != nil {
			return rejectDraft(err.Error())
		}
	default:
		return rejectDraft("only a plain text part with attachments is supported")
	}
	return nil
}

// message writes the headers from the checked values, without Bcc, and the body unchanged.
func (d *checkedDraft) message() []byte {
	var out bytes.Buffer
	out.WriteString("From: " + d.from + "\r\n")
	out.WriteString(addressHeader("To", d.to))
	out.WriteString(addressHeader("Cc", d.cc))
	out.WriteString("Subject: " + foldWords(mime.QEncoding.Encode("utf-8", d.subject)) + "\r\n")
	out.WriteString("Date: " + now().Format(time.RFC1123Z) + "\r\n")
	out.WriteString("Message-ID: " + d.id + "\r\n")
	if len(d.inReplyTo) == 1 {
		references := d.references
		if len(references) == 0 {
			references = d.inReplyTo
		}
		out.WriteString(replyHeaders(d.inReplyTo[0], references))
	}
	out.WriteString("MIME-Version: 1.0\r\nContent-Type: " + d.contentType + "\r\n")
	if d.encoding != "" {
		out.WriteString("Content-Transfer-Encoding: " + d.encoding + "\r\n")
	}
	out.WriteString("\r\n")
	out.Write(d.body)
	return out.Bytes()
}

// checkParts walks the one level of a multipart/mixed draft: one plain text part and base64 attachments, within
// the limits of a draft. It returns the metadata of the attachments.
func checkParts(body []byte, boundary string) ([]DraftAttachment, error) {
	bad := errors.New("the multipart structure is not supported")
	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	attachments := []DraftAttachment{}
	texts, total := 0, int64(0)
	for count := 0; ; count++ {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || count > maxDraftAttachments {
			return nil, bad
		}
		mediaType, _, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if err != nil {
			return nil, bad
		}
		encoding := strings.ToLower(strings.TrimSpace(part.Header.Get("Content-Transfer-Encoding")))
		if name := part.FileName(); name != "" {
			if _, ok := attachmentType(mediaType, name); !ok || encoding != "base64" || !validFileName(name) {
				return nil, bad
			}
			hash := sha256.New()
			size, err := io.Copy(hash, io.LimitReader(base64.NewDecoder(base64.StdEncoding, part), maxDraftTotalBytes+1))
			total += size
			if err != nil || total > maxDraftTotalBytes {
				return nil, errors.New("an attachment is not valid base64 or the attachments exceed 15 MiB")
			}
			attachments = append(attachments, DraftAttachment{Name: name, Type: mediaType, Size: size,
				SHA256: hex.EncodeToString(hash.Sum(nil))})
			continue
		}
		if mediaType != "text/plain" || texts > 0 {
			return nil, bad
		}
		texts++
	}
	if texts != 1 {
		return nil, bad
	}
	return attachments, nil
}

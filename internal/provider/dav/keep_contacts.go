package dav

import (
	"strings"

	"github.com/emersion/go-vcard"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// contactArgumentFields are the vCard properties the optional arguments of an update write.
var contactArgumentFields = map[string]string{
	vcard.FieldName: "structured_name", vcard.FieldEmail: "emails", vcard.FieldTelephone: "phones",
	vcard.FieldAddress: "addresses", vcard.FieldOrganization: "organization", vcard.FieldTitle: "title",
	vcard.FieldBirthday: "birthday", vcard.FieldNote: "note", vcard.FieldURL: "urls",
	vcard.FieldNickname: "nicknames", vcard.FieldCategories: "categories",
}

const (
	cardBegin = "BEGIN:VCARD"
	cardEnd   = "END:VCARD"
)

// cardLine is one property of a card with its folded continuations.
type cardLine struct{ name, text string }

func cardLines(data string) []cardLine {
	var lines []cardLine
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if len(lines) > 0 {
				lines[len(lines)-1].text += line + "\r\n"
			}
			continue
		}
		if strings.EqualFold(strings.TrimSpace(line), cardEnd) {
			break
		}
		if line == "" || strings.EqualFold(strings.TrimSpace(line), cardBegin) {
			continue
		}
		head, _, _ := strings.Cut(line, ":")
		head, _, _ = strings.Cut(head, ";")
		lines = append(lines, cardLine{strings.ToUpper(head[strings.LastIndex(head, ".")+1:]), line + "\r\n"})
	}
	return lines
}

// ReplaceContact renders the next version of the stored card: the name and the named arguments are taken
// from card, every other line is copied as stored, since decoding and encoding it again could change it.
func (s Server) ReplaceContact(op string, data []byte, card vcard.Card, named map[string]bool) (uid, body string, err error) {
	if uid, err = s.StoredContactUID(op, data); err != nil {
		return "", "", err
	}
	written, err := EncodeContact(op, card, uid)
	if err != nil {
		return "", "", err
	}
	var out strings.Builder
	out.WriteString(cardBegin + "\r\n")
	stored, ok := copyStoredLines(&out, cardLines(string(data)), named)
	if !ok {
		return "", "", provider.Fail(op, "this contact holds values in an encoding that Qatlas Connect cannot keep; change it in a contacts application")
	}
	addWrittenLines(&out, cardLines(written), stored, named)
	out.WriteString(cardEnd + "\r\n")
	if out.Len() > MaxEventBytes {
		return "", "", provider.Fail(op, "the contact could not be encoded within the size limit")
	}
	return uid, out.String(), nil
}

// copyStoredLines writes the stored lines the update keeps and reports their names. It refuses
// quoted-printable, whose soft line breaks are no folding.
func copyStoredLines(out *strings.Builder, lines []cardLine, named map[string]bool) (map[string]bool, bool) {
	stored := map[string]bool{}
	for _, line := range lines {
		argument, optional := contactArgumentFields[line.name]
		if line.name == vcard.FieldFormattedName || line.name == vcard.FieldRevision || optional && named[argument] {
			continue
		}
		head, _, _ := strings.Cut(line.text, ":")
		if strings.Contains(strings.ToUpper(head), "QUOTED-PRINTABLE") {
			return nil, false
		}
		stored[line.name] = true
		out.WriteString(line.text)
	}
	return stored, true
}

// addWrittenLines adds the name, the named arguments, and the required properties a stored card lacks.
func addWrittenLines(out *strings.Builder, lines []cardLine, stored, named map[string]bool) {
	for _, line := range lines {
		argument, optional := contactArgumentFields[line.name]
		required := line.name == vcard.FieldVersion || line.name == vcard.FieldUID || line.name == vcard.FieldName
		if line.name == vcard.FieldFormattedName || optional && named[argument] || required && !stored[line.name] {
			out.WriteString(line.text)
		}
	}
}

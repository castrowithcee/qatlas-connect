package github

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// The optional commit details of the tools that write a commit: who authored and committed it, a prepared
// signature, and the mode of a pushed file. No message here or in their failures quotes a name or an address.

// The Git tree modes a blob of given content can have; 040000 is a directory and 160000 a submodule.
const (
	modeFile       = "100644"
	modeExecutable = "100755"
	modeSymlink    = "120000"
)

const (
	maxPersonName     = 256
	maxPersonEmail    = 254
	maxSignatureBytes = 16 << 10
	signatureBegin    = "-----BEGIN PGP SIGNATURE-----"
	signatureEnd      = "-----END PGP SIGNATURE-----"
)

const commitPersonSchema = `{"type":"object","properties":{"name":{"type":"string","minLength":1,"maxLength":256},` +
	`"email":{"type":"string","minLength":1,"maxLength":254},"date":{"type":"string","maxLength":40}},` +
	`"required":["name","email"],"additionalProperties":false}`

const signatureSchema = `{"type":"string","minLength":1,"maxLength":16384}`

// commitPerson is the author or committer of a commit, sent to GitHub as given.
type commitPerson struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Date  string `json:"date,omitempty"`
}

// commitPeople are the optional author and committer arguments.
type commitPeople struct {
	Author    *commitPerson `json:"author"`
	Committer *commitPerson `json:"committer"`
}

func (p commitPeople) check() error {
	if err := checkCommitPerson("author", p.Author); err != nil {
		return err
	}
	return checkCommitPerson("committer", p.Committer)
}

func checkCommitPerson(argument string, person *commitPerson) error {
	switch {
	case person == nil:
		return nil
	case !validIdentPart(person.Name, maxPersonName):
		return invalidRequest(fmt.Sprintf("%s.name must hold 1 to %d characters without <, >, or control characters",
			argument, maxPersonName))
	case !validIdentPart(person.Email, maxPersonEmail):
		return invalidRequest(fmt.Sprintf("%s.email must hold 1 to %d characters without <, >, or control characters",
			argument, maxPersonEmail))
	}
	if person.Date != "" {
		if _, err := time.Parse(time.RFC3339, person.Date); err != nil {
			return invalidRequest(argument + ".date must be an RFC 3339 time such as 2026-01-31T12:00:00Z")
		}
	}
	return nil
}

// validIdentPart admits what Git can write into a commit's author or committer line.
func validIdentPart(value string, limit int) bool {
	return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= limit &&
		!strings.ContainsFunc(value, func(r rune) bool { return r == '<' || r == '>' || unicode.IsControl(r) })
}

// checkSignature checks the form of a prepared signature. Without the signed dates GitHub would stamp the
// current time and the signature could never verify.
func checkSignature(signature string, people commitPeople) error {
	if signature == "" {
		return nil
	}
	body := strings.TrimSpace(signature)
	if len(signature) > maxSignatureBytes || !strings.HasPrefix(body, signatureBegin) ||
		!strings.HasSuffix(body, signatureEnd) {
		return invalidRequest(fmt.Sprintf("signature must be one ASCII-armored PGP signature of at most %d KiB",
			maxSignatureBytes>>10))
	}
	if people.Author == nil || people.Author.Date == "" || (people.Committer != nil && people.Committer.Date == "") {
		return invalidRequest("signature needs author with date, and a date on committer when given")
	}
	return checkText("signature", signature)
}

// checkFileMode admits the blob modes. A symlink in place of .github or .github/workflows would move the
// workflow directory to paths the workflow lock does not cover.
func checkFileMode(file filePushEntry) error {
	switch file.Mode {
	case "", modeFile, modeExecutable:
		return nil
	case modeSymlink:
		if strings.EqualFold(file.Path, ".github") || strings.EqualFold(file.Path+"/", workflowsDir) {
			return invalidRequest("files must not make .github or .github/workflows a symlink")
		}
		return nil
	}
	return invalidRequest("mode must be 100644, 100755, or 120000")
}

func (f filePushEntry) gitMode() string {
	if f.Mode == "" {
		return modeFile
	}
	return f.Mode
}

// addTo puts the given people into a request body; an omitted one leaves the body untouched.
func (p commitPeople) addTo(body map[string]any) {
	if p.Author != nil {
		body["author"] = p.Author
	}
	if p.Committer != nil {
		body["committer"] = p.Committer
	}
}

// scrub drops GitHub's own account of a refusal when it repeats a given name or address.
func (p commitPeople) scrub(err error) error {
	var failure *provider.Error
	if !errors.As(err, &failure) || failure.Original == nil {
		return err
	}
	account := strings.ToLower(fmt.Sprintf("%+v", *failure.Original))
	for _, person := range []*commitPerson{p.Author, p.Committer} {
		if person != nil && (strings.Contains(account, strings.ToLower(person.Name)) ||
			strings.Contains(account, strings.ToLower(person.Email))) {
			scrubbed := *failure
			scrubbed.Original = nil
			return &scrubbed
		}
	}
	return err
}

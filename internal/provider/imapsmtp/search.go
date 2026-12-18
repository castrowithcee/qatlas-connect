package imapsmtp

import (
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
)

// Bounds of the typed SEARCH filters of messages.list.
const (
	MaxSearchText    = 256
	MaxHeaderName    = 64
	MaxHeaders       = 3
	MaxKeywords      = 5
	MaxKeywordLength = 64
	maxSearchSize    = 1<<32 - 1
)

// headerArgument is one HEADER search pair.
type headerArgument struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// searchArguments are the typed SEARCH filters beyond since, before, unread, and sender. A nil pointer is an
// absent argument, so an explicit empty or false value can be told apart.
type searchArguments struct {
	To         *string          `json:"to"`
	Cc         *string          `json:"cc"`
	Bcc        *string          `json:"bcc"`
	Subject    *string          `json:"subject"`
	Body       *string          `json:"body"`
	Text       *string          `json:"text"`
	Header     []headerArgument `json:"header"`
	Larger     *int64           `json:"larger"`
	Smaller    *int64           `json:"smaller"`
	On         string           `json:"on"`
	SentSince  string           `json:"sent_since"`
	SentBefore string           `json:"sent_before"`
	SentOn     string           `json:"sent_on"`
	Flagged    *bool            `json:"flagged"`
	Answered   *bool            `json:"answered"`
	Deleted    *bool            `json:"deleted"`
	Draft      *bool            `json:"draft"`
	Seen       *bool            `json:"seen"`
	Keyword    []string         `json:"keyword"`
	Unkeyword  []string         `json:"unkeyword"`
}

// searchFilters validates the typed SEARCH filters without any network access and returns them as library
// criteria. Since and Before carry the day window of on, because the library then sends ON; since and before
// are the existing filters that on excludes, and unread the one that seen must not contradict.
func searchFilters(in searchArguments, unread bool, since, before time.Time) (imap.SearchCriteria, error) {
	var c imap.SearchCriteria
	if err := addTextFilters(&c, in); err != nil {
		return c, err
	}
	if err := addSizeFilters(&c, in); err != nil {
		return c, err
	}
	if err := addDateFilters(&c, in, since, before); err != nil {
		return c, err
	}
	if err := addFlagFilters(&c, in, unread); err != nil {
		return c, err
	}
	if err := addKeywordFilters(&c, in); err != nil {
		return c, err
	}
	return c, nil
}

func addTextFilters(c *imap.SearchCriteria, in searchArguments) error {
	texts := []struct {
		name  string
		value *string
		key   string
	}{{"to", in.To, "TO"}, {"cc", in.Cc, "CC"}, {"bcc", in.Bcc, "BCC"}, {"subject", in.Subject, "SUBJECT"}}
	for _, t := range texts {
		if t.value == nil {
			continue
		}
		if err := checkSearchText(t.name, *t.value); err != nil {
			return err
		}
		c.Header = append(c.Header, imap.SearchCriteriaHeaderField{Key: t.key, Value: *t.value})
	}
	if len(in.Header) > MaxHeaders {
		return invalidRequest("header takes at most " + strconv.Itoa(MaxHeaders) + " pairs")
	}
	for _, h := range in.Header {
		if !validHeaderName(h.Name) {
			return invalidRequest("header name must be 1 to " + strconv.Itoa(MaxHeaderName) +
				" printable ASCII characters without a colon")
		}
		if !validSearchText(h.Value, 0) {
			return invalidRequest("header value must be at most " + strconv.Itoa(MaxSearchText) +
				" bytes without control characters")
		}
		c.Header = append(c.Header, imap.SearchCriteriaHeaderField{Key: h.Name, Value: h.Value})
	}
	if in.Body != nil {
		if err := checkSearchText("body", *in.Body); err != nil {
			return err
		}
		c.Body = []string{*in.Body}
	}
	if in.Text != nil {
		if err := checkSearchText("text", *in.Text); err != nil {
			return err
		}
		c.Text = []string{*in.Text}
	}
	return nil
}

func checkSearchText(name, value string) error {
	if !validSearchText(value, 1) {
		return invalidRequest(name + " must be 1 to " + strconv.Itoa(MaxSearchText) + " bytes without control characters")
	}
	return nil
}

func addSizeFilters(c *imap.SearchCriteria, in searchArguments) error {
	for _, size := range []struct {
		name  string
		value *int64
	}{{"larger", in.Larger}, {"smaller", in.Smaller}} {
		if size.value != nil && (*size.value < 0 || *size.value > maxSearchSize) {
			return invalidRequest(size.name + " must be between 0 and 4294967295 bytes")
		}
	}
	if in.Smaller != nil && *in.Smaller == 0 {
		// SMALLER 0 can match nothing, and the library sends no SMALLER for 0.
		return invalidRequest("smaller must be at least 1 byte")
	}
	if in.Larger != nil {
		c.Larger = *in.Larger
	}
	if in.Smaller != nil {
		c.Smaller = *in.Smaller
		if in.Larger != nil && *in.Smaller <= *in.Larger {
			return invalidRequest("smaller must be greater than larger")
		}
	}
	return nil
}

func addDateFilters(c *imap.SearchCriteria, in searchArguments, since, before time.Time) error {
	if in.On != "" {
		if !since.IsZero() || !before.IsZero() {
			return invalidRequest("on cannot be combined with since or before")
		}
		day, err := parseDate(in.On)
		if err != nil {
			return invalidRequest("on must be a date as YYYY-MM-DD")
		}
		c.Since, c.Before = day, day.AddDate(0, 0, 1)
	}
	var err error
	if c.SentSince, c.SentBefore, err = dateWindow("sent_since", in.SentSince, "sent_before", in.SentBefore); err != nil {
		return err
	}
	if in.SentOn != "" {
		if !c.SentSince.IsZero() || !c.SentBefore.IsZero() {
			return invalidRequest("sent_on cannot be combined with sent_since or sent_before")
		}
		day, err := parseDate(in.SentOn)
		if err != nil {
			return invalidRequest("sent_on must be a date as YYYY-MM-DD")
		}
		c.SentSince, c.SentBefore = day, day.AddDate(0, 0, 1)
	}
	return nil
}

func addFlagFilters(c *imap.SearchCriteria, in searchArguments, unread bool) error {
	if unread && in.Seen != nil {
		return invalidRequest("seen cannot be combined with unread")
	}
	if unread {
		c.NotFlag = append(c.NotFlag, imap.FlagSeen)
	}
	for _, f := range []struct {
		value *bool
		flag  imap.Flag
	}{{in.Flagged, imap.FlagFlagged}, {in.Answered, imap.FlagAnswered}, {in.Deleted, imap.FlagDeleted},
		{in.Draft, imap.FlagDraft}, {in.Seen, imap.FlagSeen}} {
		switch {
		case f.value == nil:
		case *f.value:
			c.Flag = append(c.Flag, f.flag)
		default:
			c.NotFlag = append(c.NotFlag, f.flag)
		}
	}
	return nil
}

func addKeywordFilters(c *imap.SearchCriteria, in searchArguments) error {
	if len(in.Keyword) > MaxKeywords || len(in.Unkeyword) > MaxKeywords {
		return invalidRequest("keyword and unkeyword take at most " + strconv.Itoa(MaxKeywords) + " entries each")
	}
	wanted := make(map[string]bool, len(in.Keyword))
	for _, k := range in.Keyword {
		if !validKeyword(k) {
			return errKeyword()
		}
		wanted[strings.ToLower(k)] = true
		c.Flag = append(c.Flag, imap.Flag(k))
	}
	for _, k := range in.Unkeyword {
		if !validKeyword(k) {
			return errKeyword()
		}
		if wanted[strings.ToLower(k)] {
			return invalidRequest("a keyword cannot be in both keyword and unkeyword")
		}
		c.NotFlag = append(c.NotFlag, imap.Flag(k))
	}
	return nil
}

func errKeyword() error {
	return invalidRequest("a keyword must be 1 to " + strconv.Itoa(MaxKeywordLength) +
		" IMAP atom characters and must not start with a backslash")
}

// validSearchText accepts valid UTF-8 of min to MaxSearchText bytes without control characters.
func validSearchText(value string, min int) bool {
	if len(value) < min || len(value) > MaxSearchText || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// validHeaderName accepts an RFC 5322 field name: printable ASCII (33 to 126) without a colon.
func validHeaderName(name string) bool {
	if name == "" || len(name) > MaxHeaderName {
		return false
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 33 || name[i] > 126 || name[i] == ':' {
			return false
		}
	}
	return true
}

// validKeyword accepts an IMAP atom (RFC 3501 ATOM-CHAR) that is no system flag.
func validKeyword(value string) bool {
	if value == "" || len(value) > MaxKeywordLength {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c <= ' ' || c >= 0x7f || strings.IndexByte(`(){%*"\]`, c) >= 0 {
			return false
		}
	}
	return true
}

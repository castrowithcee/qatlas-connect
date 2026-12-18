package dav

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// The two target kinds a connection combines. Each value is the last path segment of a collection below
// the discovered calendar or address book home set.
const (
	CalendarPrefix    = "calendar/"
	AddressbookPrefix = "addressbook/"

	maxTargetIDLength = 128
	// maxLongObjectID is what a generic server may use for the ID of an event, task, or contact.
	maxLongObjectID   = 255
	maxTargetsPerKind = 100
)

// Scope is the allow-list of one connection. Both lists are exact and case-sensitive; there are no
// wildcards. A kind without an entry lists nothing.
type Scope struct {
	Calendars    []string
	Addressbooks []string
}

// Of returns the list of calendars or of address books.
func (s Scope) Of(calendars bool) []string {
	if calendars {
		return s.Calendars
	}
	return s.Addressbooks
}

func contains(list []string, id string) bool {
	for _, allowed := range list {
		if allowed == id {
			return true
		}
	}
	return false
}

// Wording holds the messages about targets, which name the provider.
type Wording struct {
	// Duplicate, Empty, and TooMany refuse a target list; Form refuses an entry that is neither kind, and ID
	// one whose ID is not a single literal path segment.
	Duplicate, Empty, TooMany, Form, ID string
}

// ParseScope reads the configured targets: at least one calendar/ID or addressbook/ID entry, none named
// twice within its own kind. No error quotes a configured value.
func (w Wording) ParseScope(values []string) (Scope, error) {
	var bound Scope
	for _, raw := range values {
		kind, id, err := w.ParseTarget(strings.TrimSpace(raw))
		if err != nil {
			return Scope{}, err
		}
		list := &bound.Calendars
		if kind == "addressbook" {
			list = &bound.Addressbooks
		}
		if contains(*list, id) {
			return Scope{}, errors.New(w.Duplicate)
		}
		*list = append(*list, id)
	}
	if len(bound.Calendars)+len(bound.Addressbooks) == 0 {
		return Scope{}, errors.New(w.Empty)
	}
	if len(bound.Calendars) > maxTargetsPerKind || len(bound.Addressbooks) > maxTargetsPerKind {
		return Scope{}, errors.New(w.TooMany)
	}
	return bound, nil
}

// ParseTarget splits one target into its kind and ID.
func (w Wording) ParseTarget(raw string) (kind, id string, err error) {
	switch {
	case strings.HasPrefix(raw, CalendarPrefix):
		kind, id = "calendar", strings.TrimPrefix(raw, CalendarPrefix)
	case strings.HasPrefix(raw, AddressbookPrefix):
		kind, id = "addressbook", strings.TrimPrefix(raw, AddressbookPrefix)
	default:
		return "", "", errors.New(w.Form)
	}
	if !ValidCollectionID(id) {
		return "", "", errors.New(w.ID)
	}
	return kind, id, nil
}

// ValidCollectionID accepts one literal, decoded path segment: never empty, relative, percent-encoded,
// separated, or carrying a control character.
func ValidCollectionID(id string) bool { return validID(id, maxTargetIDLength) }

// validID is ValidCollectionID for a segment of at most max bytes.
func validID(id string, max int) bool {
	if id == "" || id == "." || id == ".." || len(id) > max || !utf8.ValidString(id) {
		return false
	}
	for _, r := range id {
		if r == '/' || r == '\\' || r == '%' || r == '?' || r == '#' || r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// Reaches builds the check that says whether a binding holds a target of the kind a tool needs; kinds maps
// each tool to its kind. A tool missing from kinds counts as reached: the check at call time still refuses
// it, while hiding it would drop a new tool silently.
func (w Wording) Reaches(kinds map[string]string) func(tool string, targets []string) (bool, []string) {
	return func(tool string, targets []string) (bool, []string) {
		kind, ok := kinds[tool]
		if !ok {
			return true, nil
		}
		for _, raw := range targets {
			if k, _, err := w.ParseTarget(strings.TrimSpace(raw)); err == nil && k == kind {
				return true, nil
			}
		}
		return false, []string{kind + "/ID"}
	}
}

package dav

import (
	"bytes"
	"strings"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-vcard"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// ETagOf returns an entity tag without its quotes. A generic server may sit behind a web server that turns
// the strong tag into a weak one on GET, so the W/ prefix is dropped there; If-Match still sends the strong
// form and the server decides.
func (s Server) ETagOf(value string) string {
	if s.Generic {
		value = strings.TrimPrefix(strings.TrimSpace(value), "W/")
	}
	return ETagOf(value)
}

// requireKind refuses a stored object that is not of the kind a tool changes. Only a generic server mixes
// events and tasks in one calendar, so any other server is not checked. An event with overrides of single
// occurrences is still an event.
func (s Server) requireKind(op string, kind writeKind, data []byte) (err error) {
	if !s.Generic {
		return nil
	}
	notValid := provider.InvalidResponse(op, s.subject()+" returned an object that cannot be read")
	defer func() {
		if recover() != nil {
			err = notValid
		}
	}()
	match := false
	if kind == contactKind {
		_, decodeErr := vcard.NewDecoder(bytes.NewReader(data)).Decode()
		match = decodeErr == nil
	} else {
		calendar, decodeErr := ical.NewDecoder(bytes.NewReader(data)).Decode()
		if decodeErr != nil {
			return notValid
		}
		events, tasks := 0, 0
		for _, child := range calendar.Children {
			switch child.Name {
			case ical.CompEvent:
				events++
			case ical.CompToDo:
				tasks++
			}
		}
		match = kind == eventKind && events > 0 && tasks == 0 || kind == taskKind && tasks > 0 && events == 0
	}
	if !match {
		article := "a "
		if strings.ContainsAny(kind.noun[:1], "aeiou") {
			article = "an "
		}
		return provider.Fail(op, "the id does not name "+article+kind.noun+", nothing was changed")
	}
	return nil
}

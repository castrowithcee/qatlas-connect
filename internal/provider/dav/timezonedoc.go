package dav

import (
	"fmt"
	"strings"
	"time"
)

// Years whose offset changes a time zone document lists.
const (
	firstZoneYear = 1970
	lastZoneYear  = 2037
)

type observance struct {
	kind     string
	from, to int
}

// TimezoneDocument returns an iCalendar object with exactly one VTIMEZONE for an IANA time zone name, the
// form of the CalDAV calendar-timezone property. Every offset change from 1970 to 2037 is listed as a date.
// It reports false for any other name.
func TimezoneDocument(productID, name string) (string, bool) {
	if !validTimezone(name) {
		return "", false
	}
	loc, _ := time.LoadLocation(name)
	t := time.Date(firstZoneYear, 1, 1, 0, 0, 0, 0, loc)
	_, offset := t.Zone()
	base := observance{observanceKind(t), offset, offset}
	order := []observance{base}
	onsets := map[observance][]string{base: {t.Format(icalLocal)}}
	for {
		_, end := t.ZoneBounds()
		if end.IsZero() || end.UTC().Year() > lastZoneYear {
			break
		}
		if !end.After(t) {
			t = t.Add(24 * time.Hour)
			continue
		}
		_, from := t.Zone()
		t = end
		_, to := t.Zone()
		if from == to {
			continue
		}
		key := observance{observanceKind(t), from, to}
		if onsets[key] == nil {
			order = append(order, key)
		}
		// The onset is the local time of the offset that ends.
		onsets[key] = append(onsets[key], end.UTC().Add(time.Duration(from)*time.Second).Format(icalLocal))
	}
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:" + productID + "\r\nBEGIN:VTIMEZONE\r\nTZID:" + name + "\r\n")
	for _, key := range order {
		b.WriteString("BEGIN:" + key.kind + "\r\nDTSTART:" + onsets[key][0] + "\r\nTZOFFSETFROM:" + utcOffset(key.from) +
			"\r\nTZOFFSETTO:" + utcOffset(key.to) + "\r\n")
		for _, onset := range onsets[key][1:] {
			b.WriteString("RDATE:" + onset + "\r\n")
		}
		b.WriteString("END:" + key.kind + "\r\n")
	}
	b.WriteString("END:VTIMEZONE\r\nEND:VCALENDAR\r\n")
	return b.String(), true
}

func observanceKind(t time.Time) string {
	if t.IsDST() {
		return "DAYLIGHT"
	}
	return "STANDARD"
}

// utcOffset writes an offset in seconds as +hhmm, with seconds only where the zone has them.
func utcOffset(seconds int) string {
	sign := "+"
	if seconds < 0 {
		sign, seconds = "-", -seconds
	}
	out := fmt.Sprintf("%s%02d%02d", sign, seconds/3600, seconds/60%60)
	if seconds%60 != 0 {
		out += fmt.Sprintf("%02d", seconds%60)
	}
	return out
}

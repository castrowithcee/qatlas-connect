package dav

import (
	"strings"
	"testing"

	"github.com/emersion/go-ical"
)

func TestTimezoneDocumentListsTheOffsetChanges(t *testing.T) {
	text, ok := TimezoneDocument("-//Test//EN", "Europe/Zurich")
	if !ok {
		t.Fatal("refused")
	}
	calendar, err := ical.NewDecoder(strings.NewReader(text)).Decode()
	if err != nil || len(calendar.Children) != 1 || calendar.Children[0].Name != ical.CompTimezone {
		t.Fatalf("document = %q, err = %v", text, err)
	}
	// Daylight saving time of 2026 starts at 02:00 standard time and ends at 03:00 summer time.
	for _, want := range []string{"TZID:Europe/Zurich\r\n", "BEGIN:DAYLIGHT", "RDATE:20260329T020000\r\n",
		"RDATE:20261025T030000\r\n", "TZOFFSETFROM:+0100\r\nTZOFFSETTO:+0200\r\n", "RDATE:2037"} {
		if !strings.Contains(text, want) {
			t.Errorf("document lacks %q", want)
		}
	}
	if TimezoneID(text) != "Europe/Zurich" {
		t.Errorf("TimezoneID = %q", TimezoneID(text))
	}
}

func TestTimezoneDocumentWithoutChangesAndInvalidNames(t *testing.T) {
	text, ok := TimezoneDocument("-//Test//EN", "UTC")
	if !ok || strings.Count(text, "BEGIN:STANDARD") != 1 || strings.Contains(text, "RDATE") {
		t.Errorf("UTC = %q, %v", text, ok)
	}
	for _, name := range []string{"", "Local", "Europe/Nowhere", "Europe/Zurich\r\nX:1", "<tz>"} {
		if _, ok := TimezoneDocument("-//Test//EN", name); ok {
			t.Errorf("%q accepted", name)
		}
	}
}

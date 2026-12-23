package nextcloud

import (
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

// The properties only a new calendar takes. They are sent in the one MKCALENDAR request.

const (
	maxCalendarOrder = 2147483647
	// A default alarm is at most 366 days before or after the start.
	maxAlarmOffset = 366 * 24 * 60 * 60

	alarmOffsetSchema = `{"type":"integer","minimum":-31622400,"maximum":31622400}`

	calendarCreateSchema = `"description":{"type":"string","minLength":1,"maxLength":1024},` +
		`"timezone":{"type":"string","minLength":1,"maxLength":64},` +
		`"order":{"type":"integer","minimum":0,"maximum":2147483647},` +
		`"transparency":{"type":"string","enum":["opaque","transparent"]},` +
		`"default_alarm_timed":` + alarmOffsetSchema + `,"default_alarm_all_day":` + alarmOffsetSchema + `,` +
		`"disable_alarm_notifications":{"type":"boolean"}`
)

var calendarCreateOptionArguments = []capability.Argument{
	{Name: "description", Description: "Description, at most 1024 bytes"},
	{Name: "timezone", Description: "IANA default time zone such as Europe/Zurich"},
	{Name: "order", Description: "Sort position among the calendars, 0 or more"},
	{Name: "transparency", Description: "opaque (default) counts the events as busy, transparent as free"},
	{Name: "default_alarm_timed", Description: "Default reminder of events with a time, in seconds from the " +
		"start; negative is before it"},
	{Name: "default_alarm_all_day", Description: "Default reminder of all-day events, in seconds from the start " +
		"of the day; 32400 is 09:00 that day"},
	{Name: "disable_alarm_notifications", Description: "True sends no reminder notifications for this calendar"},
}

type calendarCreateOptions struct {
	Description       string `json:"description"`
	Timezone          string `json:"timezone"`
	Order             *int64 `json:"order"`
	Transparency      string `json:"transparency"`
	DefaultAlarmTimed *int64 `json:"default_alarm_timed"`
	DefaultAlarmAll   *int64 `json:"default_alarm_all_day"`
	DisableAlarms     *bool  `json:"disable_alarm_notifications"`
}

// properties validates the options and returns their elements for the MKCALENDAR body, "" without any.
// Every text is escaped. The Nextcloud namespace is declared on its elements, so a body without them stays
// as it is.
func (o calendarCreateOptions) properties(op string) (string, error) {
	var b strings.Builder
	if o.Description != "" {
		text, ok := dav.ValidText(strings.TrimSpace(o.Description), dav.MaxDescriptionLength, true)
		if !ok || text == "" {
			return "", providerError(op, "description must be plain text of at most 1024 bytes")
		}
		b.WriteString(`<c:calendar-description>` + xmlText(text) + `</c:calendar-description>`)
	}
	if o.Timezone != "" {
		document, ok := dav.TimezoneDocument(eventProductID, o.Timezone)
		if !ok {
			return "", providerError(op, "timezone must be an IANA time zone name such as Europe/Zurich")
		}
		b.WriteString(`<c:calendar-timezone>` + xmlText(document) + `</c:calendar-timezone>`)
	}
	if o.Order != nil {
		if *o.Order < 0 || *o.Order > maxCalendarOrder {
			return "", providerError(op, "order must be 0 to 2147483647")
		}
		b.WriteString(`<a:calendar-order>` + strconv.FormatInt(*o.Order, 10) + `</a:calendar-order>`)
	}
	switch o.Transparency {
	case "":
	case "opaque", "transparent":
		b.WriteString(`<c:schedule-calendar-transp><c:` + o.Transparency + `/></c:schedule-calendar-transp>`)
	default:
		return "", providerError(op, "transparency must be opaque or transparent")
	}
	if err := o.writeAlarms(op, &b); err != nil {
		return "", err
	}
	return b.String(), nil
}

func (o calendarCreateOptions) writeAlarms(op string, b *strings.Builder) error {
	write := func(name, value string) {
		b.WriteString(`<nc:` + name + ` xmlns:nc="http://nextcloud.com/ns">` + value + `</nc:` + name + `>`)
	}
	for _, alarm := range []struct {
		name   string
		offset *int64
	}{{"default-alarm-part-day", o.DefaultAlarmTimed}, {"default-alarm-full-day", o.DefaultAlarmAll}} {
		if alarm.offset == nil {
			continue
		}
		if *alarm.offset < -maxAlarmOffset || *alarm.offset > maxAlarmOffset {
			return providerError(op, "a default alarm is at most 31622400 seconds before or after the start")
		}
		write(alarm.name, strconv.FormatInt(*alarm.offset, 10))
	}
	if o.DisableAlarms != nil {
		// Nextcloud stores the flag as a number; its own client sends 1 or 0.
		value := "0"
		if *o.DisableAlarms {
			value = "1"
		}
		write("disable-alarm-notifications", value)
	}
	return nil
}

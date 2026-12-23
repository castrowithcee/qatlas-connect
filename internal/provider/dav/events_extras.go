package dav

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

const (
	maxDurationLength = 32
	maxAlarmRepeat    = 100
)

// durationPattern is the dur-value of RFC 5545.
var durationPattern = regexp.MustCompile(`^[+-]?P(\d+W|\d+D(T(\d+H(\d+M(\d+S)?)?|\d+M(\d+S)?|\d+S))?|` +
	`T(\d+H(\d+M(\d+S)?)?|\d+M(\d+S)?|\d+S))$`)

// AlarmInput is a reminder to write. It is always a DISPLAY alarm: no other action is offered, so an
// argument can never make a server send mail or fetch an address.
type AlarmInput struct {
	Trigger        string `json:"trigger"`
	TriggerRelated string `json:"trigger_related"`
	Duration       string `json:"duration"`
	Repeat         int    `json:"repeat"`
	Description    string `json:"description"`
}

// EventExtras are the optional members of an event that only a create tool offers. A provider offers them by
// adding EventCreateExtraSchemas and EventCreateExtraArguments to its descriptor.
type EventExtras struct {
	Categories []string     `json:"categories"`
	Alarms     []AlarmInput `json:"alarms"`
	URL        string       `json:"url"`
	Transp     string       `json:"transp"`
	Class      string       `json:"class"`
}

// EventCreateExtraSchemas are the input schema members of EventExtras.
const EventCreateExtraSchemas = `"categories":` + listItemSchema + `64` + listSchemaClose + `,` +
	`"alarms":{"type":"array","maxItems":20,"items":{"type":"object","properties":{` +
	`"trigger":{"type":"string","minLength":3,"maxLength":32},` +
	`"trigger_related":{"type":"string","enum":["START","END"]},` +
	`"duration":{"type":"string","minLength":3,"maxLength":32},` +
	`"repeat":{"type":"integer","minimum":1,"maximum":100},` +
	`"description":{"type":"string","maxLength":1024}},"required":["trigger"],"additionalProperties":false}},` +
	`"url":{"type":"string","minLength":1,"maxLength":256},` +
	`"transp":{"type":"string","enum":["OPAQUE","TRANSPARENT"]},` +
	`"class":{"type":"string","enum":["PUBLIC","PRIVATE","CONFIDENTIAL"]}`

// EventCreateExtraArguments describes EventExtras for the capability descriptors.
var EventCreateExtraArguments = []capability.Argument{
	{Name: "categories", Description: "At most 20 categories of 64 bytes"},
	{Name: "alarms", Description: "At most 20 display reminders {trigger, trigger_related, duration, repeat, description}. " +
		"trigger is a duration from the start such as -PT15M or -P1D, or a UTC time YYYYMMDDTHHMMSSZ; " +
		"trigger_related END counts a duration from the end; duration and repeat (1 to 100) come together; " +
		"description is the summary by default"},
	{Name: "url", Description: "http or https address of the event without credentials, at most 256 bytes; never followed"},
	{Name: "transp", Description: "OPAQUE (busy) or TRANSPARENT (free)"},
	{Name: "class", Description: "PUBLIC, PRIVATE, or CONFIDENTIAL"},
}

// checkExtras validates the extras without any I/O and returns them in their written form. An alarm without a
// description takes the summary, which RFC 5545 requires of a DISPLAY alarm.
func checkExtras(summary string, in EventExtras) (EventExtras, error) {
	bad := func(message string) (EventExtras, error) {
		return EventExtras{}, &provider.InvalidRequestError{Message: message}
	}
	var ok bool
	if in.Categories, ok = textList(in.Categories, maxEventCategory); !ok {
		return bad("an event takes at most 20 categories of 1 to 64 bytes without control characters")
	}
	if in.URL != "" && !validURL(in.URL) {
		return bad("url must be an http or https URL without credentials, at most 256 bytes")
	}
	switch in.Transp = strings.ToUpper(in.Transp); in.Transp {
	case "", "OPAQUE", "TRANSPARENT":
	default:
		return bad("transp must be OPAQUE or TRANSPARENT")
	}
	switch in.Class = strings.ToUpper(in.Class); in.Class {
	case "", "PUBLIC", "PRIVATE", "CONFIDENTIAL":
	default:
		return bad("class must be PUBLIC, PRIVATE, or CONFIDENTIAL")
	}
	if len(in.Alarms) > maxAlarmsPerEvent {
		return bad("an event takes at most 20 alarms")
	}
	alarms := make([]AlarmInput, len(in.Alarms))
	for i, alarm := range in.Alarms {
		var err error
		if alarms[i], err = checkAlarm(summary, alarm); err != nil {
			return EventExtras{}, err
		}
	}
	in.Alarms = alarms
	return in, nil
}

func absoluteTrigger(value string) bool {
	_, err := time.Parse(icalUTC, value)
	return err == nil
}

func validDuration(value string) bool {
	return len(value) <= maxDurationLength && durationPattern.MatchString(value)
}

func checkAlarm(summary string, alarm AlarmInput) (AlarmInput, error) {
	bad := func(message string) (AlarmInput, error) {
		return AlarmInput{}, &provider.InvalidRequestError{Message: message}
	}
	absolute := absoluteTrigger(alarm.Trigger)
	if !absolute && !validDuration(alarm.Trigger) {
		return bad("an alarm trigger must be a duration such as -PT15M or a UTC time YYYYMMDDTHHMMSSZ")
	}
	switch alarm.TriggerRelated {
	case "":
	case "START", "END":
		if absolute {
			return bad("trigger_related applies only to a duration trigger")
		}
	default:
		return bad("trigger_related must be START or END")
	}
	if (alarm.Duration == "") != (alarm.Repeat == 0) || alarm.Repeat < 0 || alarm.Repeat > maxAlarmRepeat {
		return bad("an alarm takes duration and repeat only together, repeat from 1 to 100")
	}
	if alarm.Duration != "" && (!validDuration(alarm.Duration) || strings.HasPrefix(alarm.Duration, "-")) {
		return bad("an alarm duration must be a positive duration such as PT5M")
	}
	if alarm.Description == "" {
		alarm.Description = summary
	}
	text, ok := ValidText(alarm.Description, maxCommentLength, true)
	if !ok {
		return bad("an alarm description must be at most 1024 bytes without control characters")
	}
	alarm.Description = text
	return alarm, nil
}

// addExtras writes the extras of a checked draft into the event.
func addExtras(event *ical.Component, extras EventExtras) {
	if len(extras.Categories) > 0 {
		prop := ical.NewProp(ical.PropCategories)
		prop.SetTextList(extras.Categories)
		event.Props.Set(prop)
	}
	// URL is a URI, so it is not text-escaped; validURL has refused control characters and spaces.
	if extras.URL != "" {
		event.Props.Set(valueProp(ical.PropURL, extras.URL, ""))
	}
	if extras.Transp != "" {
		event.Props.SetText(ical.PropTransparency, extras.Transp)
	}
	if extras.Class != "" {
		event.Props.SetText(ical.PropClass, extras.Class)
	}
	for _, alarm := range extras.Alarms {
		event.Children = append(event.Children, alarmComponent(alarm))
	}
}

func alarmComponent(alarm AlarmInput) *ical.Component {
	comp := ical.NewComponent(ical.CompAlarm)
	comp.Props.SetText(ical.PropAction, "DISPLAY")
	comp.Props.SetText(ical.PropDescription, alarm.Description)
	trigger := valueProp(ical.PropTrigger, alarm.Trigger, "")
	if absoluteTrigger(alarm.Trigger) {
		trigger.Params.Set(ical.ParamValue, "DATE-TIME")
	}
	if alarm.TriggerRelated != "" {
		trigger.Params.Set(ical.ParamRelated, alarm.TriggerRelated)
	}
	comp.Props.Set(trigger)
	if alarm.Repeat > 0 {
		comp.Props.Set(valueProp(ical.PropDuration, alarm.Duration, ""))
		comp.Props.Set(valueProp(ical.PropRepeat, strconv.Itoa(alarm.Repeat), ""))
	}
	return comp
}

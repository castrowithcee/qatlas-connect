package dav

import (
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// eventArgumentProps are the properties each argument of an update writes; start is handled apart.
var eventArgumentProps = map[string][]string{
	"summary": {ical.PropSummary}, "description": {ical.PropDescription}, "location": {ical.PropLocation},
	"end": {ical.PropDateTimeEnd, ical.PropDuration}, "status": {ical.PropStatus},
	"rrule": {ical.PropRecurrenceRule}, "organizer": {ical.PropOrganizer}, "attendees": {ical.PropAttendee},
	"categories": {ical.PropCategories}, "url": {ical.PropURL}, "transp": {ical.PropTransparency},
	"class": {ical.PropClass},
}

// EventUpdate is a checked change of an event. The members it does not name are those of the stored event.
type EventUpdate struct {
	op, productID string
	input         EventInput
	named         map[string]bool
}

// NewEventUpdate validates the named arguments without any I/O.
func NewEventUpdate(op, productID string, input EventInput, named map[string]bool) (*EventUpdate, error) {
	if input.Organizer != nil && *input.Organizer == (PersonInput{}) {
		input.Organizer = nil
	}
	update := &EventUpdate{op: op, productID: productID, input: input, named: named}
	if _, err := update.draft(nil); err != nil {
		return nil, err
	}
	return update, nil
}

// draft completes what start needs from the stored one: whether it is a date and its time zone. Before the
// stored event is read, the form of start stands in for it.
func (u *EventUpdate) draft(stored *ical.Prop) (*EventDraft, error) {
	input := u.input
	if !u.named["all_day"] {
		input.AllDay = len(input.Start) == len(dateLayout)
		if stored != nil {
			input.AllDay = stored.ValueType() == ical.ValueDate
		}
	}
	if !u.named["timezone"] && !input.AllDay && !strings.HasSuffix(input.Start, "Z") {
		input.Timezone = "UTC"
		if stored != nil {
			input.Timezone = stored.Params.Get(ical.ParamTimezoneID)
		}
	}
	if !u.named["end"] {
		input.End = laterThan(input)
	}
	return NewEventDraft(u.op, u.productID, input)
}

// laterThan is an end that only lets start be validated; an update that does not name end never writes it.
func laterThan(input EventInput) string {
	if input.AllDay {
		return ""
	}
	layout := localLayout
	if strings.HasSuffix(input.Start, "Z") {
		layout = utcLayout
	}
	start, err := time.Parse(layout, input.Start)
	if err != nil {
		return input.Start
	}
	return start.Add(24 * time.Hour).Format(layout)
}

// Replace renders the next version of the stored event: the named arguments are written, everything else is
// kept as stored, including alarms and properties Qatlas Connect does not model.
func (u *EventUpdate) Replace(current ExistingEvent, now time.Time) (string, error) {
	stored := current.event
	start := stored.Props.Get(ical.PropDateTimeStart)
	draft, err := u.draft(start)
	if err != nil {
		return "", err
	}
	built := draft.component(current.UID, current.Sequence+1, now)
	props := mergeProps(stored.Props, built.Props, u.named, eventArgumentProps)
	for _, name := range []string{ical.PropUID, ical.PropDateTimeStamp, ical.PropSequence} {
		props[name] = built.Props[name]
	}
	if stored.Props.Get(ical.PropLastModified) != nil {
		props.SetDateTime(ical.PropLastModified, now.UTC())
	}
	moved := !sameMoment(start, draft.start)
	if moved {
		props.Set(draft.start)
	}
	if err := u.checkTimes(stored.Props, props, moved); err != nil {
		return "", err
	}
	event := &ical.Component{Name: ical.CompEvent, Props: props}
	for _, child := range stored.Children {
		if child.Name != ical.CompAlarm || !u.named["alarms"] {
			event.Children = append(event.Children, child)
		}
	}
	event.Children = append(event.Children, built.Children...)
	calendar := newCalendar(u.productID, append(zonesFor(current.calendar, event), event)...)
	for name, values := range current.calendar.Props {
		if name != ical.PropVersion && name != ical.PropProductID {
			calendar.Props[name] = values
		}
	}
	return encodeCalendar(u.op, "event", calendar)
}

func sameMoment(a, b *ical.Prop) bool {
	return a != nil && a.Value == b.Value && a.ValueType() == b.ValueType() &&
		a.Params.Get(ical.ParamTimezoneID) == b.Params.Get(ical.ParamTimezoneID)
}

// checkTimes refuses a change that leaves a kept end, rule end, or exception date behind.
func (u *EventUpdate) checkTimes(stored, next ical.Props, moved bool) error {
	exceptions := stored.Get(ical.PropExceptionDates) != nil || stored.Get(ical.PropRecurrenceDates) != nil
	if exceptions && (moved || ruleOf(stored) != ruleOf(next)) {
		return provider.Fail(u.op, "this series has excluded or added dates that a new start or rrule would break; change it in a calendar application")
	}
	if !moved {
		return nil
	}
	start := next.Get(ical.PropDateTimeStart)
	if !u.named["end"] && !keptEndFits(stored.Get(ical.PropDateTimeStart), start, next) {
		return provider.Fail(u.op, "the stored end does not fit the new start; name end too")
	}
	if !u.named["rrule"] && !untilFits(ruleOf(next), start) {
		return provider.Fail(u.op, "the UNTIL of the stored rrule does not fit the new start; name rrule too")
	}
	return nil
}

func ruleOf(props ical.Props) string {
	if prop := props.Get(ical.PropRecurrenceRule); prop != nil {
		return prop.Value
	}
	return ""
}

func keptEndFits(old, start *ical.Prop, next ical.Props) bool {
	if end := next.Get(ical.PropDateTimeEnd); end != nil {
		return follows(start, end)
	}
	return next.Get(ical.PropDuration) == nil || old != nil && old.ValueType() == start.ValueType()
}

// untilFits reports whether the UNTIL of a rule has the value type of start and is not before it.
func untilFits(rule string, start *ical.Prop) bool {
	for _, part := range strings.Split(rule, ";") {
		name, value, _ := strings.Cut(part, "=")
		if !strings.EqualFold(name, "UNTIL") {
			continue
		}
		if (len(value) == len(icalDate)) != (start.ValueType() == ical.ValueDate) {
			return false
		}
		from, err := start.DateTime(time.UTC)
		for _, layout := range []string{icalDate, icalUTC, icalLocal} {
			if until, parseErr := time.Parse(layout, value); parseErr == nil {
				return err == nil && !until.Before(from)
			}
		}
		return false
	}
	return true
}

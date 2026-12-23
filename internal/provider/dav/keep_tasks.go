package dav

import (
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// taskArgumentProps are the properties each argument of an update writes.
var taskArgumentProps = map[string][]string{
	"title": {ical.PropSummary}, "description": {ical.PropDescription},
	"status": {ical.PropStatus, ical.PropCompleted}, "priority": {ical.PropPriority}, "due": {ical.PropDue},
	"percent": {ical.PropPercentComplete}, "categories": {ical.PropCategories}, "start": {ical.PropDateTimeStart},
	"location": {ical.PropLocation}, "url": {ical.PropURL},
}

// take carries over the relations and the stored task itself.
func (c *TaskCarry) take(calendar *ical.Calendar, task *ical.Component) {
	c.Related = task.Props.Values(ical.PropRelatedTo)
	c.calendar, c.task = calendar, task
}

// Replace renders the next version of the stored task: the named arguments are written from the draft,
// everything else is kept as stored.
func (d *TaskDraft) Replace(op string, current ExistingTask, named map[string]bool, now time.Time) (string, error) {
	stored := current.Carry.task
	completed := stored.Props.Get(ical.PropCompleted) != nil ||
		strings.EqualFold(textOf(stored, ical.PropStatus), "COMPLETED")
	if completed && !named["status"] && named["percent"] && d.percent != 100 {
		return "", provider.Fail(op, "this task is completed, so percent does not fit; name status too")
	}
	built := d.component(current.UID, current.Carry, now)
	props := mergeProps(stored.Props, built.Props, named, taskArgumentProps)
	for _, name := range []string{ical.PropUID, ical.PropDateTimeStamp, ical.PropLastModified, ical.PropSequence} {
		props[name] = built.Props[name]
	}
	if named["status"] {
		d.setCompletion(props, built.Props, completed, named["percent"])
	}
	if start, due := props.Get(ical.PropDateTimeStart), props.Get(ical.PropDue); (named["start"] || named["due"]) &&
		start != nil && due != nil && !follows(start, due) {
		return "", provider.Fail(op, "start and due must both be dates or both be times, with due later than start; name both")
	}
	task := &ical.Component{Name: ical.CompToDo, Props: props, Children: stored.Children}
	calendar := newCalendar(d.productID, append(zonesFor(current.Carry.calendar, task), task)...)
	return encodeCalendar(op, "task", calendar)
}

// setCompletion keeps STATUS and PERCENT-COMPLETE in line with a named status.
func (d *TaskDraft) setCompletion(props, built ical.Props, wasCompleted, percentNamed bool) {
	if d.noStatus {
		delete(props, ical.PropStatus)
	}
	switch {
	case d.status == "COMPLETED":
		props[ical.PropPercentComplete] = built[ical.PropPercentComplete]
	case wasCompleted && !percentNamed:
		if prop := props.Get(ical.PropPercentComplete); prop != nil && strings.TrimSpace(prop.Value) == "100" {
			delete(props, ical.PropPercentComplete)
		}
	}
}

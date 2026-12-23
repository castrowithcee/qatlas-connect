package dav

import (
	"github.com/emersion/go-ical"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// TaskExtras are the optional members of a task that only a create tool offers. A provider offers them by
// adding TaskCreateExtraSchemas and TaskCreateExtraArguments to its descriptor.
type TaskExtras struct {
	Start    string `json:"start"`
	Location string `json:"location"`
	URL      string `json:"url"`
}

// TaskCreateExtraSchemas are the input schema members of TaskExtras.
const TaskCreateExtraSchemas = `"start":{"type":"string","minLength":10,"maxLength":40},` +
	`"location":{"type":"string","maxLength":256},` +
	`"url":{"type":"string","minLength":1,"maxLength":256}`

// TaskCreateExtraArguments describes TaskExtras for the capability descriptors.
var TaskCreateExtraArguments = []capability.Argument{
	{Name: "start", Description: "Start in the form of due, both dates or both times; due must be later"},
	{Name: "location", Description: "Location"},
	{Name: "url", Description: "http or https address of the task without credentials, at most 256 bytes; never followed"},
}

// setExtras validates the extras without any I/O; the due date must already be set. RFC 5545 requires DTSTART
// and DUE to have the same value type and DUE to be later.
func (draft *TaskDraft) setExtras(in TaskExtras) error {
	if in.Start != "" {
		start, err := momentProp(ical.PropDateTimeStart, in.Start)
		if err != nil {
			return &provider.InvalidRequestError{Message: "start must be a date YYYY-MM-DD or an RFC 3339 time"}
		}
		// Both forms sort as text within one value type, and the two types differ in length.
		if due := draft.due; due != nil && (len(due.Value) != len(start.Value) || due.Value <= start.Value) {
			return &provider.InvalidRequestError{Message: "start and due must both be dates or both be times, with due later than start"}
		}
		draft.start = start
	}
	location, ok := ValidText(in.Location, MaxLocationLength, true)
	if !ok {
		return &provider.InvalidRequestError{Message: "location must be at most 256 bytes without control characters"}
	}
	if in.URL != "" && !validURL(in.URL) {
		return &provider.InvalidRequestError{Message: "url must be an http or https URL without credentials, at most 256 bytes"}
	}
	draft.location, draft.url = location, in.URL
	return nil
}

// addExtras writes the extras of a checked draft into the task.
func (draft *TaskDraft) addExtras(task *ical.Component) {
	if draft.start != nil {
		task.Props.Set(draft.start)
	}
	if draft.location != "" {
		task.Props.SetText(ical.PropLocation, draft.location)
	}
	// URL is a URI, so it is not text-escaped; validURL has refused control characters and spaces.
	if draft.url != "" {
		task.Props.Set(valueProp(ical.PropURL, draft.url, ""))
	}
}

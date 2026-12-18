package genericdav

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

const taskSchema = `{"type":"object","properties":{` +
	`"id":{"type":"string"},"uid":{"type":"string"},"title":{"type":"string"},"description":{"type":"string"},` +
	`"status":{"type":"string"},"priority":{"type":"integer"},"due":{"type":"string"},` +
	`"completed":{"type":"string"},"percent":{"type":"integer"},` +
	`"categories":{"type":"array","items":{"type":"string"}},"parent_uid":{"type":"string"},` +
	`"etag":{"type":"string"}},"required":["id"],"additionalProperties":false}`

var taskRisk = capability.Risk{
	Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
	Confirmation: capability.ConfirmationNone, OpenWorld: true, DataSensitivity: tasksSensitivity,
}

var calendarArgument = capability.Argument{Name: "calendar",
	Description: "ID of an allow-listed calendar, the ID of its calendar/ID target", Required: true}

var taskFields = []capability.Field{
	{Name: "id", Description: "Last path segment of the task resource, the id argument of the get tool"},
	{Name: "uid", Description: "iCalendar UID, untrusted data"},
	{Name: "title", Description: "Title, untrusted data"},
	{Name: "description", Description: "Description, untrusted data, capped; the list tool cuts it shorter"},
	{Name: "status", Description: "NEEDS-ACTION, IN-PROCESS, COMPLETED, or CANCELLED when the task carries one"},
	{Name: "priority", Description: "Priority from 1 (highest) to 9 when the task carries one"},
	{Name: "due", Description: "Due as a date, a UTC time ending in Z, or a local time without zone"},
	{Name: "completed", Description: "Time of completion in the form of due, for a finished task"},
	{Name: "percent", Description: "Percent complete from 1 to 100 when the task carries one"},
	{Name: "categories", Description: "At most 20 categories, untrusted data"},
	{Name: "parent_uid", Description: "UID of the parent task; subtasks are not resolved into a tree"},
	{Name: "etag", Description: "Entity tag of the current version of the task"},
	{Name: "count", Description: "Number of reported tasks"},
	{Name: "truncated", Description: "True when more tasks match than limit allows"},
}

var tasksList = capability.Descriptor{
	ID: Provider + ".tasks.list", Version: 1, Title: "List calendar tasks",
	Description: "List the tasks (VTODO) of one allow-listed calendar that supports tasks, optionally only open " +
		"or completed ones and only those with a due date in a range (tasks without one are left out), ordered " +
		"by due date; the result is limited and compact",
	Tags: []string{"dav", "calendar", "task", "list"}, Risk: taskRisk, Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + calendarArgSchema + `,` +
		`"state":{"type":"string","enum":["open","completed"]},` +
		`"due_from":{"type":"string","minLength":20,"maxLength":40},"due_to":{"type":"string","minLength":20,"maxLength":40},` +
		`"limit":{"type":"integer","minimum":1,"maximum":200}},"required":["calendar"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"calendar":{"type":"string"},` +
		`"tasks":{"type":"array","items":` + taskSchema + `},"count":{"type":"integer"},` +
		`"truncated":{"type":"boolean"}},"required":["calendar","tasks","count"],"additionalProperties":false}`),
	Arguments: []capability.Argument{
		calendarArgument,
		{Name: "state", Description: "open for tasks that are not completed or cancelled, completed for finished ones; all tasks by default"},
		{Name: "due_from", Description: "Start of the due range, which leaves out tasks without a due date, as an RFC 3339 time, for example 2026-03-01T00:00:00Z"},
		{Name: "due_to", Description: "End of the due range as an RFC 3339 time after due_from"},
		{Name: "limit", Description: "Maximum number of tasks, 50 by default and at most 200"},
	},
	Fields: taskFields,
	Examples: []capability.Example{{
		Description: "List the open tasks of one calendar due in March 2026",
		Arguments: json.RawMessage(`{"calendar":"tasks","state":"open","due_from":"2026-03-01T00:00:00Z",` +
			`"due_to":"2026-04-01T00:00:00Z"}`),
	}},
}

var tasksGet = capability.Descriptor{
	ID: Provider + ".tasks.get", Version: 1, Title: "Read a calendar task",
	Description: "Read one task of an allow-listed calendar that supports tasks, with its structured fields and entity tag",
	Tags:        []string{"dav", "calendar", "task", "get"}, Risk: taskRisk, Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + calendarArgSchema + `,` +
		`"id":{"type":"string","minLength":1,"maxLength":255}},"required":["calendar","id"],` +
		`"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"calendar":{"type":"string"},` +
		`"task":` + taskSchema + `},"required":["calendar","task"],"additionalProperties":false}`),
	Arguments: []capability.Argument{
		calendarArgument,
		{Name: "id", Description: "Task id as the list tool reports it: one path segment of the task resource", Required: true},
	},
	Fields: taskFields,
	Examples: []capability.Example{{
		Description: "Read one task the list tool reported",
		Arguments:   json.RawMessage(`{"calendar":"tasks","id":"errand.ics"}`),
	}},
}

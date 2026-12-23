package genericdav

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

const taskFieldSchemas = `"title":{"type":"string","minLength":1,"maxLength":256},` +
	`"description":{"type":"string","maxLength":4096},` +
	`"status":{"type":"string","enum":["NEEDS-ACTION","IN-PROCESS","COMPLETED","CANCELLED"]},` +
	`"priority":{"type":"integer","minimum":0,"maximum":9},"due":{"type":"string","minLength":10,"maxLength":40},` +
	`"percent":{"type":"integer","minimum":0,"maximum":100},` +
	`"categories":{"type":"array","maxItems":20,"items":{"type":"string","minLength":1,"maxLength":64}}`

const taskParentSchema = `"parent_uid":{"type":"string","minLength":1,"maxLength":256}`

func taskWriteRisk(effect capability.Effect, idempotency capability.Idempotency) capability.Risk {
	return capability.Risk{Effect: effect, Idempotency: idempotency,
		Confirmation: capability.ConfirmationRequired, OpenWorld: true, DataSensitivity: tasksSensitivity}
}

var taskFieldArguments = []capability.Argument{
	{Name: "title", Description: "Title of the task", Required: true},
	{Name: "description", Description: "Description; line breaks are kept"},
	{Name: "status", Description: "NEEDS-ACTION (default), IN-PROCESS, COMPLETED, or CANCELLED; COMPLETED also sets percent 100 and the completion time"},
	{Name: "priority", Description: "Priority from 1 (highest) to 9; 0 or omitted for none"},
	{Name: "due", Description: "Due as a date YYYY-MM-DD or an RFC 3339 time, stored in UTC"},
	{Name: "percent", Description: "Percent complete from 1 to 100; omitted for none"},
	{Name: "categories", Description: "At most 20 categories"},
}

var (
	taskIDArgument = capability.Argument{Name: "id", Required: true,
		Description: "Task id as tasks.list or tasks.get reports it"}
	taskETagArgument = capability.Argument{Name: "etag", Required: true,
		Description: "Entity tag of the task version to change, as tasks.get or tasks.list reports it"}
)

var tasksCreate = capability.Descriptor{
	ID: Provider + ".tasks.create", Version: 1, Title: "Create a calendar task",
	Description: "Create one task (VTODO) in an allow-listed calendar from structured fields. Qatlas Connect builds " +
		"the iCalendar object itself and generates the UID and the resource id; nothing raw comes from an argument. " +
		"Without parent_uid one read-only check refuses a calendar that does not support tasks; with it one query " +
		"must find exactly one task of the calendar with that UID, else nothing is written. One PUT with " +
		"If-None-Match: * stores it, so no existing task can be replaced. Recurrence and alarms are not " +
		"supported. The request is never repeated after an unclear result",
	Tags: []string{"dav", "calendar", "task", "create"}, Provider: Provider,
	Risk: taskWriteRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + calendarArgSchema + `,` + taskFieldSchemas + `,` +
		taskParentSchema + `},"required":["calendar","title"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + writeOutProps + `,"uid":{"type":"string"},` +
		`"etag":{"type":"string"},"created":{"type":"boolean"}},"required":["calendar","id","uid","created"],` +
		`"additionalProperties":false}`),
	Arguments: append(append([]capability.Argument{calendarArgument}, taskFieldArguments...),
		capability.Argument{Name: "parent_uid", Description: "UID of a task of the same calendar that becomes the parent"}),
	Fields: []capability.Field{
		{Name: "id", Description: "Generated resource id, the id argument of the other task tools"},
		{Name: "uid", Description: "Generated iCalendar UID"},
		{Name: "etag", Description: "Entity tag of the new task when the server reports one"},
		{Name: "created", Description: "True when the server accepted the task"},
	},
	Examples: []capability.Example{{Description: "Create a task due on a day",
		Arguments: json.RawMessage(`{"calendar":"tasks","title":"Send invoice","due":"2026-03-10","priority":3}`)}},
}

var tasksUpdate = capability.Descriptor{
	ID: Provider + ".tasks.update", Version: 1, Title: "Replace a calendar task",
	Description: "Change one task of an allow-listed calendar by structured fields, bound to its etag; this is also how a " +
		"task is completed. " +
		"Every optional argument the call omits keeps the stored value; an empty value removes it. " +
		"One GET reads the task first and refuses a changed etag, an object that is no task, and content Qatlas " +
		"Connect does not write, such as recurrence, alarms, attachments, or extensions; then one PUT with If-Match " +
		"follows. UID and parent relation are kept and SEQUENCE is raised. The request is never repeated after an " +
		"unclear result",
	Tags: []string{"dav", "calendar", "task", "update"}, Provider: Provider,
	Risk: taskWriteRisk(capability.EffectUpdate, capability.IdempotencyIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + calendarArgSchema + `,` + idArgSchema + `,` +
		etagArgSchema + `,` + dav.UpdateSchema(taskFieldSchemas) +
		`},"required":["calendar","id","etag","title"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + writeOutProps + `,"uid":{"type":"string"},` +
		`"etag":{"type":"string"},"updated":{"type":"boolean"}},"required":["calendar","id","uid","updated"],` +
		`"additionalProperties":false}`),
	Arguments: append([]capability.Argument{calendarArgument, taskIDArgument, taskETagArgument}, dav.UpdateArguments(taskFieldArguments)...),
	Fields: []capability.Field{
		{Name: "id", Description: "Task id"},
		{Name: "uid", Description: "iCalendar UID of the task, kept"},
		{Name: "etag", Description: "Entity tag of the new version when the server reports one"},
		{Name: "updated", Description: "True when the server accepted the task"},
	},
	Examples: []capability.Example{{Description: "Complete a task",
		Arguments: json.RawMessage(`{"calendar":"tasks","id":"errand.ics","etag":"e1","title":"Send invoice","status":"COMPLETED"}`)}},
}

var tasksDelete = capability.Descriptor{
	ID: Provider + ".tasks.delete", Version: 1, Title: "Delete a calendar task",
	Description: "Delete one task of an allow-listed calendar for good, bound to its etag. One GET first proves " +
		"that the object is a task, not an event, and still carries the etag, then one DELETE with If-Match " +
		"follows. A changed etag deletes nothing. The request is never repeated after an unclear result",
	Tags: []string{"dav", "calendar", "task", "delete", "permanent"}, Provider: Provider,
	RequiresToolAllowList: true,
	Risk:                  taskWriteRisk(capability.EffectDelete, capability.IdempotencyIdempotent),
	InputSchema: json.RawMessage(`{"type":"object","properties":{` + calendarArgSchema + `,` + idArgSchema + `,` +
		etagArgSchema + `},"required":["calendar","id","etag"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{` + writeOutProps + `,"deleted":{"type":"boolean"}},` +
		`"required":["calendar","id","deleted"],"additionalProperties":false}`),
	Arguments: []capability.Argument{calendarArgument, taskIDArgument, taskETagArgument},
	Fields: []capability.Field{
		{Name: "id", Description: "Task id"},
		{Name: "deleted", Description: "True when the server accepted the deletion"},
	},
	Examples: []capability.Example{{Description: "Delete a task",
		Arguments: json.RawMessage(`{"calendar":"tasks","id":"errand.ics","etag":"e1"}`)}},
}

// TaskWriteResult is the result of the task create, update, and delete tools.
type TaskWriteResult = dav.TaskWriteResult

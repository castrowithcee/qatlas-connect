package dav

import (
	"context"
	"encoding/json"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// TaskWriteResult is the result of the task create, update, and delete tools.
type TaskWriteResult = EventWriteResult

type taskWriteArguments struct {
	Calendar string `json:"calendar"`
	ID       string `json:"id"`
	ETag     string `json:"etag"`
	TaskInput
}

// TasksCreate creates one task in an allow-listed calendar.
func (t Tools) TasksCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "create task"
	input, err := decode[taskWriteArguments](op, raw)
	if err != nil {
		return nil, err
	}
	if input.ID != "" || input.ETag != "" {
		return nil, provider.Fail(op, "the id of a new task is generated and takes no etag")
	}
	bound, _, err := t.writeTarget(op, "task", resolved, true, input.Calendar, "", "", false)
	if err != nil {
		return nil, err
	}
	draft, err := NewTaskDraft(op, t.ProductID, input.TaskInput)
	if err != nil {
		return nil, err
	}
	uid, err := RandomID()
	if err != nil {
		return nil, provider.Fail(op, "a task id could not be generated")
	}
	body, err := draft.Encode(op, uid, TaskCarry{}, time.Now())
	if err != nil {
		return nil, err
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	if draft.ParentUID() != "" {
		err = client.requireParentTask(ctx, op, input.Calendar, draft.ParentUID())
	} else {
		err = client.requireTaskCalendar(ctx, op, input.Calendar)
	}
	if err != nil {
		return nil, err
	}
	home, err := client.Home(ctx, op, true)
	if err != nil {
		return nil, err
	}
	id := uid + ".ics"
	header, err := client.mutate(ctx, op, taskKind, methodPut, append(append([]string{}, home...), input.Calendar, id), "", body)
	if err != nil {
		return nil, err
	}
	return &TaskWriteResult{Calendar: input.Calendar, ID: id, UID: uid, ETag: client.Server.ETagOf(header.Get("ETag")),
		Created: true}, nil
}

// TasksUpdate replaces one task of an allow-listed calendar, bound to its etag.
func (t Tools) TasksUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "update task"
	input, err := decode[taskWriteArguments](op, raw)
	if err != nil {
		return nil, err
	}
	bound, etag, err := t.writeTarget(op, "task", resolved, true, input.Calendar, input.ID, input.ETag, true)
	if err != nil {
		return nil, err
	}
	if input.ParentUID != "" {
		return nil, provider.Fail(op, "the parent of a task is set when it is created and kept by an update")
	}
	draft, err := NewTaskDraft(op, t.ProductID, input.TaskInput)
	if err != nil {
		return nil, err
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	data, header, path, err := client.object(ctx, op, true, input.Calendar, input.ID)
	if err != nil {
		return nil, err
	}
	current, err := client.Server.ExistingTaskOf(op, data)
	if err != nil {
		return nil, err
	}
	if served := header.Get("ETag"); served != "" && client.Server.ETagOf(served) != etag {
		return nil, errPrecondition(op, taskKind.noun)
	}
	body, err := draft.Encode(op, current.UID, current.Carry, time.Now())
	if err != nil {
		return nil, err
	}
	out, err := client.mutate(ctx, op, taskKind, methodPut, path, etag, body)
	if err != nil {
		return nil, err
	}
	return &TaskWriteResult{Calendar: input.Calendar, ID: input.ID, UID: current.UID,
		ETag: client.Server.ETagOf(out.Get("ETag")), Updated: true}, nil
}

// TasksDelete deletes one task of an allow-listed calendar, bound to its etag.
func (t Tools) TasksDelete(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "delete task"
	input, err := decode[taskWriteArguments](op, raw)
	if err != nil {
		return nil, err
	}
	bound, etag, err := t.writeTarget(op, "task", resolved, true, input.Calendar, input.ID, input.ETag, true)
	if err != nil {
		return nil, err
	}
	if err := t.remove(ctx, op, resolved, secrets, red, bound, taskKind, true, input.Calendar, input.ID, etag); err != nil {
		return nil, err
	}
	return &TaskWriteResult{Calendar: input.Calendar, ID: input.ID, Deleted: true}, nil
}

// requireParentTask proves with one REPORT on the bound calendar that exactly one task carries the UID. The
// answer is checked again, so a server that ignores the filter cannot make a foreign task a parent.
func (c *Client) requireParentTask(ctx context.Context, op, calendar, uid string) error {
	base, resources, err := c.report(ctx, op, true, calendar, TaskParentQueryBody(uid), false)
	if err != nil {
		return err
	}
	found := 0
	for i := range resources {
		id, err := c.childID(op, resources[i].Href, base)
		if err != nil {
			return err
		}
		if id == "" || c.Failure(&resources[i], op) != nil {
			continue
		}
		if task, err := ParseTask(resources[i].Text[KeyCalendar], 0); err == nil && task.UID == uid {
			found++
		}
	}
	if found != 1 {
		return provider.Fail(op, "parent_uid must name exactly one task of this calendar, nothing was changed")
	}
	return nil
}

package dav

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// taskListDescription caps the description of a listed task; the get tool reports it in full length.
const taskListDescription = 512

// TasksPage is the result of the task list tool.
type TasksPage struct {
	Calendar  string `json:"calendar"`
	Tasks     []Task `json:"tasks"`
	Count     int    `json:"count"`
	Truncated bool   `json:"truncated,omitempty"`
}

// TaskResult is the result of the task get tool.
type TaskResult struct {
	Calendar string `json:"calendar"`
	Task     Task   `json:"task"`
}

type taskArguments struct {
	Calendar string `json:"calendar"`
	State    string `json:"state"`
	DueFrom  string `json:"due_from"`
	DueTo    string `json:"due_to"`
	Limit    int    `json:"limit"`
	ID       string `json:"id"`
}

// TasksList lists the tasks of one allow-listed calendar that supports tasks.
func (t Tools) TasksList(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "list tasks"
	input, err := decode[taskArguments](op, raw)
	if err != nil {
		return nil, err
	}
	bound, err := t.allowed(op, resolved, true, input.Calendar)
	if err != nil {
		return nil, err
	}
	if input.State != "" && input.State != TaskOpen && input.State != TaskCompleted {
		return nil, provider.Fail(op, "state must be open or completed")
	}
	from, to, err := ParseTaskRange(op, input.DueFrom, input.DueTo)
	if err != nil {
		return nil, err
	}
	limit, err := listLimit(op, input.Limit)
	if err != nil {
		return nil, err
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	if err := client.requireTaskCalendar(ctx, op, input.Calendar); err != nil {
		return nil, err
	}
	return client.listTasks(ctx, input.Calendar, input.State, from, to, limit)
}

// TasksGet reads one task of an allow-listed calendar that supports tasks.
func (t Tools) TasksGet(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "read task"
	input, err := decode[taskArguments](op, raw)
	if err != nil {
		return nil, err
	}
	bound, err := t.allowed(op, resolved, true, input.Calendar)
	if err != nil {
		return nil, err
	}
	if input.State != "" || input.DueFrom != "" || input.DueTo != "" || input.Limit != 0 {
		return nil, provider.Fail(op, "the get tool takes no filter arguments")
	}
	if !t.validObject(input.ID) {
		return nil, provider.Fail(op, "the task id must be one literal path segment as the list tool reports it")
	}
	client, err := t.Open(ctx, resolved, secrets, red, bound)
	if err != nil {
		return nil, err
	}
	if err := client.requireTaskCalendar(ctx, op, input.Calendar); err != nil {
		return nil, err
	}
	return client.getTask(ctx, input.Calendar, input.ID)
}

// requireTaskCalendar proves with one PROPFIND of depth 0 that the calendar exists and may hold tasks. A
// calendar that reports no component list accepts every component (RFC 4791), so only a list without VTODO
// refuses.
func (c *Client) requireTaskCalendar(ctx context.Context, op, calendar string) error {
	home, err := c.Home(ctx, op, true)
	if err != nil {
		return err
	}
	resources, err := c.propfind(ctx, op, append(append([]string{}, home...), calendar), "0", CalendarsBody)
	if err != nil {
		return err
	}
	if len(resources) != 1 || !resources[0].Read || !resources[0].Calendar {
		return provider.InvalidResponse(op, c.Server.subject()+" did not answer with the requested calendar node")
	}
	segments, err := c.homeChild(op, resources[0].Href, home)
	if err != nil {
		return err
	}
	if len(segments) != len(home)+1 || segments[len(home)] != calendar {
		return provider.InvalidResponse(op, c.Server.subject()+" did not answer with the requested calendar node")
	}
	if components := resources[0].Components; len(components) > 0 && !contains(components, "VTODO") {
		return provider.Fail(op, "this calendar does not support tasks")
	}
	return nil
}

func (c *Client) listTasks(ctx context.Context, calendar, state, from, to string, limit int) (*TasksPage, error) {
	const op = "list tasks"
	base, resources, err := c.report(ctx, op, true, calendar, TaskQueryBody(state, from, to), false)
	if err != nil {
		return nil, err
	}
	page := &TasksPage{Calendar: calendar, Tasks: []Task{}}
	seen := map[string]bool{}
	for i := range resources {
		id, err := c.childID(op, resources[i].Href, base)
		if err != nil {
			return nil, err
		}
		if id == "" || c.Failure(&resources[i], op) != nil || seen[id] {
			continue
		}
		seen[id] = true
		task, err := ParseTask(resources[i].Text[KeyCalendar], taskListDescription)
		if err != nil || !task.MatchesState(state) {
			continue
		}
		task.ID = id
		task.ETag = c.Server.ETagOf(resources[i].Text[KeyETag])
		page.Tasks = append(page.Tasks, *task)
	}
	sort.Slice(page.Tasks, func(i, j int) bool {
		a, b := page.Tasks[i], page.Tasks[j]
		if a.Due != b.Due {
			// Tasks without a due date come last.
			return b.Due == "" || a.Due != "" && a.Due < b.Due
		}
		return a.ID < b.ID
	})
	page.Tasks, page.Truncated = truncate(page.Tasks, limit)
	page.Count = len(page.Tasks)
	return page, nil
}

func (c *Client) getTask(ctx context.Context, calendar, id string) (*TaskResult, error) {
	const op = "read task"
	data, header, _, err := c.object(ctx, op, true, calendar, id)
	if err != nil {
		return nil, err
	}
	task, err := ParseTask(string(data), MaxTaskDescription)
	if errors.Is(err, ErrNoTask) {
		return nil, provider.Fail(op, "the id does not name a task")
	}
	if err != nil {
		return nil, provider.InvalidResponse(op, c.Server.subject()+" returned a task that is not a valid iCalendar object")
	}
	task.ID = id
	task.ETag = c.Server.ETagOf(header.Get("ETag"))
	return &TaskResult{Calendar: calendar, Task: *task}, nil
}

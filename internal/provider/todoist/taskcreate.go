package todoist

import (
	"context"
	"encoding/json"
	"math"
	"net/http"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

var tasksCreate = taskTool(changing(capability.EffectCreate, capability.IdempotencyNonIdempotent, descriptor("tasks",
	"create", "Create a Todoist task",
	"Create one task in a project of an explicit Todoist connection, optionally in a section or below a parent "+
		"task of that connection; a repeated call creates a second task"+retryNote,
	[]string{"tasks", "create"},
	`{"type":"object","properties":{"content":`+contentSchema+`,"project_id":`+idSchema+`,"section_id":`+idSchema+`,`+
		`"parent_id":`+idSchema+`,`+taskFieldInput+`,`+
		`"deadline_date":`+dateSchema+`,"order":`+taskOrderSchema+`},"required":["content"],"additionalProperties":false}`,
	json.RawMessage(taskSchema),
	append([]capability.Argument{
		{Name: "content", Description: "Task title, at most 500 characters on one line", Required: true},
		{Name: "project_id", Description: "Project of the connection; the connection's only project when omitted, " +
			"the Inbox on a * connection", Target: "project"},
		{Name: "section_id", Description: "Section of a project of the connection; excludes parent_id"},
		{Name: "parent_id", Description: "Task of the connection the new task becomes a subtask of; excludes section_id"},
	}, append(append([]capability.Argument{}, taskFieldArguments...),
		capability.Argument{Name: "deadline_date", Description: "Deadline as YYYY-MM-DD, separate from the due date"},
		capability.Argument{Name: "order", Description: "Position of the task in its project or section"})...),
	taskOutputFields,
	[]capability.Example{{
		Description: "Create a task due tomorrow",
		Arguments:   json.RawMessage(`{"content":"Send the invoice","project_id":"6XGgm6PHrGgMpCFX","due_string":"tomorrow"}`),
	}})))

const taskOrderSchema = `{"type":"integer","minimum":-2147483648,"maximum":2147483647}`

// newTask is what a task create takes beyond the values an update sets as well.
type newTask struct {
	ProjectID    string `json:"project_id"`
	SectionID    string `json:"section_id"`
	ParentID     string `json:"parent_id"`
	DeadlineDate string `json:"deadline_date"`
	Order        *int   `json:"order"`
	taskFields
}

// valid checks a new task before anything is read. No error quotes a value.
func (arguments newTask) valid(bound scope) error {
	if arguments.Content == nil {
		return invalidRequest("content is required")
	}
	if err := checkIDs(map[string]string{"project_id": arguments.ProjectID, "section_id": arguments.SectionID,
		"parent_id": arguments.ParentID}); err != nil {
		return err
	}
	if err := arguments.check(); err != nil {
		return err
	}
	if err := bound.selectProject(arguments.ProjectID); err != nil {
		return err
	}
	if arguments.SectionID != "" && arguments.ParentID != "" {
		return invalidRequest("name section_id or parent_id, not both; a subtask stays in the section of its parent")
	}
	if arguments.DeadlineDate != "" && !validDate(arguments.DeadlineDate) {
		return invalidRequest("deadline_date must be a date as YYYY-MM-DD")
	}
	if arguments.Order != nil && (*arguments.Order < math.MinInt32 || *arguments.Order > math.MaxInt32) {
		return invalidRequest("order must be a 32-bit integer")
	}
	return nil
}

func prepareTasksCreate(bound scope, arguments struct {
	newTask
}) (run, error) {
	const op = "create task"
	if err := arguments.valid(bound); err != nil {
		return nil, err
	}
	project, section := arguments.ProjectID, arguments.SectionID
	// Without a place a task lands in the inbox, which an exclusion could name, so only an unrestricted
	// connection may omit it.
	if project == "" && section == "" && arguments.ParentID == "" && !bound.unrestricted() {
		var ok bool
		if project, section, ok = bound.defaultPlacement(); !ok {
			return nil, invalidRequest("name project_id, section_id, or parent_id; a connection with several " +
				"targets has no default place")
		}
	}
	body := arguments.body()
	if arguments.DeadlineDate != "" {
		body["deadline_date"] = arguments.DeadlineDate
	}
	if arguments.Order != nil {
		body["order"] = *arguments.Order
	}
	return func(ctx context.Context, c *Client) (any, error) {
		resolved, err := c.placement(ctx, op, project, section, arguments.ParentID)
		if err != nil {
			return nil, err
		}
		if resolved != "" {
			body["project_id"] = resolved
		}
		if section != "" {
			body["section_id"] = section
		}
		if arguments.ParentID != "" {
			body["parent_id"] = arguments.ParentID
		}
		var raw rawTask
		if err := c.change(ctx, op, http.MethodPost, "/tasks", body, &raw); err != nil {
			return nil, err
		}
		return c.changedTask(ctx, op, raw)
	}, nil
}

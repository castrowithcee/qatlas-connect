package todoist

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

var commentsCreate = changing(capability.EffectCreate, capability.IdempotencyNonIdempotent, descriptor("comments",
	"create", "Create a Todoist comment",
	"Add one text comment to exactly one task or one project of an explicit Todoist connection, without an "+
		"attachment; a repeated call adds a second comment"+retryNote,
	[]string{"comments", "create"},
	`{"type":"object","properties":{"task_id":`+idSchema+`,"project_id":`+idSchema+`,"content":`+commentTextSchema+`,`+
		`"uids_to_notify":`+notifySchema+`},`+
		`"required":["content"],"additionalProperties":false}`,
	json.RawMessage(commentSchema),
	[]capability.Argument{
		{Name: "task_id", Description: "Task to comment on; give task_id or project_id"},
		{Name: "project_id", Description: "Project of the connection to comment on"},
		{Name: "content", Description: "Comment text in Markdown, at most 15000 characters; stored as given", Required: true},
		{Name: "uids_to_notify", Description: "User IDs to notify about the comment, at most 100"},
	},
	commentOutputFields,
	[]capability.Example{{Description: "Comment on a task",
		Arguments: json.RawMessage(`{"task_id":"6X7rM8997g3RQmvh","content":"Waiting for the signed offer"}`)}}))

const (
	maxNotify    = 100
	notifySchema = `{"type":"array","maxItems":100,"items":` + idSchema + `}`
)

// userIDs turns user IDs into the integers Todoist takes for a notification.
func userIDs(values []string) ([]int64, error) {
	if len(values) > maxNotify {
		return nil, invalidRequest("uids_to_notify holds at most 100 user IDs")
	}
	var ids []int64
	for _, value := range values {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id <= 0 {
			return nil, invalidRequest("uids_to_notify holds numeric Todoist user IDs")
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func prepareCommentsCreate(bound scope, arguments struct {
	TaskID    string   `json:"task_id"`
	ProjectID string   `json:"project_id"`
	Content   string   `json:"content"`
	Notify    []string `json:"uids_to_notify"`
}) (run, error) {
	const op = "create comment"
	if (arguments.TaskID == "") == (arguments.ProjectID == "") {
		return nil, invalidRequest("name exactly one of task_id and project_id")
	}
	if err := checkIDs(map[string]string{"task_id": arguments.TaskID, "project_id": arguments.ProjectID}); err != nil {
		return nil, err
	}
	if err := checkComment(arguments.Content); err != nil {
		return nil, err
	}
	notify, err := userIDs(arguments.Notify)
	if err != nil {
		return nil, err
	}
	if err := bound.selectProject(arguments.ProjectID); err != nil {
		return nil, err
	}
	body := map[string]any{"content": arguments.Content}
	if arguments.TaskID != "" {
		body["task_id"] = arguments.TaskID
	} else {
		body["project_id"] = arguments.ProjectID
	}
	if len(notify) > 0 {
		body["uids_to_notify"] = notify
	}
	return func(ctx context.Context, c *Client) (any, error) {
		if err := c.requireProject(ctx, op, arguments.ProjectID); err != nil {
			return nil, err
		}
		if arguments.TaskID != "" {
			if err := c.taskInScope(ctx, op, arguments.TaskID); err != nil {
				return nil, err
			}
		}
		var raw rawComment
		if err := c.change(ctx, op, http.MethodPost, "/comments", body, &raw); err != nil {
			return nil, err
		}
		if raw.ID == "" {
			return nil, invalidChange(op, true)
		}
		comment := commentOf(raw)
		return &comment, nil
	}, nil
}

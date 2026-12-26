package n8n

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// The folder of a workflow: what workflows.get and workflows.list report and workflows.update moves.

// WorkflowFolder is the folder a workflow lies in: a folder, or TopLevel. It is absent when n8n reports none,
// and is never null, which a result trimmed of empty members could not tell from absent. Name is untrusted data.
type WorkflowFolder struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	TopLevel bool   `json:"top_level,omitempty"`
}

// parentFolder reads the folder n8n reported for this workflow, nil when it reported none that is usable.
func (w workflowJSON) parentFolder() *WorkflowFolder {
	var parent *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if len(w.ParentFolder) == 0 || json.Unmarshal(w.ParentFolder, &parent) != nil {
		return nil
	}
	if parent == nil {
		return &WorkflowFolder{TopLevel: true}
	}
	if !validTargetID(parent.ID) {
		return nil
	}
	return &WorkflowFolder{ID: parent.ID, Name: cappedTextN(parent.Name, maxFolderNameLength)}
}

// visibleFolder is parentFolder for output. A folder outside the boundary, or one that cannot be placed, is
// reduced to its ID; it belongs to the owning project, so an unreachable one hides its name too.
func (c *Client) visibleFolder(ctx context.Context, op string, w workflowJSON) *WorkflowFolder {
	folder := w.parentFolder()
	if folder == nil || folder.TopLevel {
		return folder
	}
	owner := w.ownerProjectID()
	visible := !c.scope.restrictsProjects() || owner != "" && c.scope.reachesProject(owner)
	if visible && c.scope.boundsFolders() {
		inside, err := c.folderInBounds(ctx, op, owner, folder.ID)
		visible = inside && err == nil
	}
	if !visible {
		folder.Name = ""
	}
	return folder
}

const unconfirmedMove = "n8n did not report the folder of this workflow, so the move is not confirmed; " +
	"check the folder in n8n"

// WorkflowUpdated is the answer of workflows.update; the folder members are set only when a move was asked.
type WorkflowUpdated struct {
	WorkflowDetail
	ParentFolder *WorkflowFolder `json:"parent_folder,omitempty"`
	FolderNotice string          `json:"folder_notice,omitempty"`
}

// updatedOf answers an update from the re-read workflow and holds it to the move the body asked for.
func (c *Client) updatedOf(ctx context.Context, op string, workflow workflowJSON,
	body map[string]any) (*WorkflowUpdated, error) {
	out := &WorkflowUpdated{WorkflowDetail: detailOf(workflow)}
	want, asked := body["parentFolderId"]
	if !asked {
		return out, nil
	}
	reported := workflow.parentFolder()
	if reported == nil {
		out.FolderNotice = unconfirmedMove
		return out, nil
	}
	if id, _ := want.(string); reported.ID != id {
		return nil, &provider.Error{Class: provider.ClassInvalidResponse, Op: op,
			Message: "n8n did not report the requested folder after the change" + uncertain}
	}
	out.ParentFolder = c.visibleFolder(ctx, op, workflow)
	return out, nil
}

// addFolderMove adds the move the caller asked for to an update body: omitted sends nothing, null is the top
// level.
func addFolderMove(body map[string]any, raw json.RawMessage) error {
	id, set, err := folderRef("parent_folder_id", raw)
	switch {
	case err != nil:
		return err
	case !set:
	case id == rootFolderID:
		body["parentFolderId"] = nil
	default:
		body["parentFolderId"] = id
	}
	return nil
}

const workflowFolderSchema = `{"type":"object","properties":{"id":{"type":"string"},"name":{"type":"string"},` +
	`"top_level":{"type":"boolean"}},"additionalProperties":false}`

var workflowFolderFields = []capability.Field{
	{Name: "parent_folder", Description: "Folder of the workflow: id and name (untrusted data), or top_level " +
		"true when it lies in no folder; only the id for a folder outside the targets of the connection; absent " +
		"when n8n did not report it"},
}

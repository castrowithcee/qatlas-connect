package n8n

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// maxTreeFolders bounds the folders of one project read to prove where a workflow lies.
const maxTreeFolders = 5000

// folderTree maps every folder of one project to its parent, "" for the top level.
type folderTree map[string]string

const incompleteTree = "the folders of the project could not be read completely"

// projectFolderTree reads all folders of a project. It fails closed: an answer that is incomplete, too large,
// or does not place every folder yields no tree.
func (c *Client) projectFolderTree(ctx context.Context, op, projectID string) (folderTree, error) {
	tree := folderTree{}
	for skip := 0; ; {
		query := url.Values{"select": {`["id","parentFolder"]`}, "skip": {strconv.Itoa(skip)},
			"take": {strconv.Itoa(maxListLimit)}}
		var page foldersPageJSON
		if err := c.get(ctx, op, foldersPath(projectID), query, &page, maxResponseBytes); err != nil {
			return nil, err
		}
		if page.Count == nil || *page.Count > maxTreeFolders {
			return nil, invalidResponse(op, incompleteTree)
		}
		for _, f := range page.Data {
			parent, reported := f.parent()
			if _, seen := tree[f.ID]; seen || !reported || !validTargetID(f.ID) {
				return nil, invalidResponse(op, incompleteTree)
			}
			tree[f.ID] = parent
		}
		skip += len(page.Data)
		if len(tree) == *page.Count {
			return tree, nil
		}
		if len(page.Data) == 0 || len(tree) > *page.Count {
			return nil, invalidResponse(op, incompleteTree)
		}
	}
}

// within reports whether folderID is ancestor or lies below it. A chain that leaves the tree or runs in a
// circle cannot be decided.
func (t folderTree) within(folderID, ancestor string) (inside, decided bool) {
	for steps := 0; steps <= len(t); steps++ {
		if folderID == ancestor {
			return true, true
		}
		if folderID == "" {
			return false, true
		}
		parent, ok := t[folderID]
		if !ok {
			return false, false
		}
		folderID = parent
	}
	return false, false
}

// workflowFolder reads the folder of one workflow: "" at the top level or when n8n does not know the
// workflow. An instance that reports no parentFolder cannot place it.
func (c *Client) workflowFolder(ctx context.Context, op, workflowID string) (string, error) {
	workflow, err := c.fetchWorkflow(ctx, op, workflowID)
	if err != nil {
		if failure, ok := err.(*provider.Error); ok && failure.Class == provider.ClassNotFound {
			return "", nil
		}
		return "", err
	}
	var parent *struct {
		ID string `json:"id"`
	}
	if len(workflow.ParentFolder) == 0 || json.Unmarshal(workflow.ParentFolder, &parent) != nil ||
		parent != nil && !validTargetID(parent.ID) {
		return "", invalidRequest("this n8n instance did not report the folder of a workflow, so the folder " +
			"cannot be deleted on this connection")
	}
	if parent == nil {
		return "", nil
	}
	return parent.ID, nil
}

// refuseExcludedWorkflowsBelow stops the deletion of a folder that holds an excluded workflow at any depth.
// The refusal names neither.
func (c *Client) refuseExcludedWorkflowsBelow(ctx context.Context, op, projectID, folderID string) error {
	var folders []string
	for _, workflowID := range c.scope.excludedWorkflows {
		folder, err := c.workflowFolder(ctx, op, workflowID)
		if err != nil {
			return err
		}
		if folder != "" {
			folders = append(folders, folder)
		}
	}
	if len(folders) == 0 {
		return nil
	}
	tree, err := c.projectFolderTree(ctx, op, projectID)
	if err != nil {
		return err
	}
	if _, ok := tree[folderID]; !ok {
		return &provider.Error{Class: provider.ClassNotFound, Op: op, Message: "n8n does not hold this folder"}
	}
	for _, folder := range folders {
		// A folder outside this project's tree belongs to another project and is not touched.
		if _, here := tree[folder]; !here {
			continue
		}
		if inside, decided := tree.within(folder, folderID); inside || !decided {
			return invalidRequest("the folder holds objects outside the targets of this connection, or that " +
				"cannot be checked, so it cannot be deleted")
		}
	}
	return nil
}

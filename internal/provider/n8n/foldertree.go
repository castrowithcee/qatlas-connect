package n8n

import (
	"context"
	"net/url"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// maxTreeFolders bounds the folders of one project read to prove where a workflow lies.
const maxTreeFolders = 5000

// folderTree maps every folder of one project to its parent, "" for the top level.
type folderTree map[string]string

const incompleteTree = "the folders of the project could not be read completely"

// folderTreeRead is the kept outcome of reading the folders of one project.
type folderTreeRead struct {
	tree folderTree
	err  error
}

// projectFolderTree reads all folders of a project once per client, which lives for one call. It fails closed:
// an answer that is incomplete, too large, or does not place every folder yields no tree.
func (c *Client) projectFolderTree(ctx context.Context, op, projectID string) (folderTree, error) {
	read, known := c.trees[projectID]
	if !known {
		read.tree, read.err = c.readFolderTree(ctx, op, projectID)
		if c.trees == nil {
			c.trees = map[string]folderTreeRead{}
		}
		c.trees[projectID] = read
	}
	return read.tree, read.err
}

func (c *Client) readFolderTree(ctx context.Context, op, projectID string) (folderTree, error) {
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

// chain returns the folder and its ancestors up to the top level, nil when the chain leaves the tree or runs in
// a circle.
func (t folderTree) chain(folderID string) []string {
	var chain []string
	for id := folderID; id != ""; id = t[id] {
		if _, ok := t[id]; !ok || len(chain) == len(t) {
			return nil
		}
		chain = append(chain, id)
	}
	return chain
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
	folder := workflow.parentFolder()
	if folder == nil {
		return "", invalidRequest("this n8n instance did not report the folder of a workflow, so the folder " +
			"cannot be deleted on this connection")
	}
	return folder.ID, nil
}

// refuseExcludedBelow stops the deletion of a folder that holds an excluded folder or workflow at any depth.
// The refusal names neither.
func (c *Client) refuseExcludedBelow(ctx context.Context, op, projectID, folderID string) error {
	folders := append([]string{}, c.scope.excludedFolders...)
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
		if chain := tree.chain(folder); chain == nil || contains(chain, folderID) {
			return invalidRequest("the folder holds objects outside the targets of this connection, or that " +
				"cannot be checked, so it cannot be deleted")
		}
	}
	return nil
}

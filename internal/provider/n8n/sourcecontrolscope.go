package n8n

import (
	"context"
	"net/url"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

const sourceControlOutside = "source control would touch objects outside the targets of this connection"

// excludesSourceFile reports whether a file of the source control status belongs to the excluded part of
// the instance. Tags and variables stay: the variables file holds the global variables only (project
// variables are exported as stubs inside the project file). A workflow, credential, data table, or folder
// is placed by the owner project the status reports; one without it cannot be placed and counts as
// excluded where a project is excluded, as does a file of any other type. Folder files count as excluded where
// a folder is. The folder of a workflow or project is decided by (*Client).excludesFile.
func (s scope) excludesSourceFile(f sourceControlFileJSON) bool {
	if !s.hasExclusions() {
		return false
	}
	switch f.Type {
	case "tags", "variables":
		return false
	case "project":
		return s.excludesProject(f.ID)
	case "workflow":
		if s.excludesWorkflow(f.ID) {
			return true
		}
		return s.ownerUnplacedOrExcluded(f)
	case "folders":
		return len(s.excludedFolders) > 0 || s.ownerUnplacedOrExcluded(f)
	case "credential", "datatable":
		return s.ownerUnplacedOrExcluded(f)
	}
	return true
}

func (s scope) ownerUnplacedOrExcluded(f sourceControlFileJSON) bool {
	if len(s.excludedProjects) == 0 {
		return false
	}
	return f.Owner == nil || f.Owner.ProjectID == "" || s.excludesProject(f.Owner.ProjectID)
}

// excludesPushFile decides a named object of a push. A folder cannot be placed from its name, and the folder
// file covers the folders of every project, so folders are refused where a project or folder is excluded.
func (s scope) excludesPushFile(f pushFile, status map[pushFile]sourceControlFileJSON) bool {
	switch f.Type {
	case "tags", "variables":
		return false
	case "folders":
		return len(s.excludedProjects) > 0 || len(s.excludedFolders) > 0
	case "project":
		return s.excludesProject(f.ID)
	}
	if f.Type == "workflow" && s.excludesWorkflow(f.ID) {
		return true
	}
	if len(s.excludedProjects) == 0 {
		return false
	}
	file, known := status[f]
	return !known || s.excludesSourceFile(file)
}

// excludesFile is excludesSourceFile with the folder exclusions, which need the provider: a project file counts
// as excluded when the project holds an excluded folder, a workflow file when its folder does or is unknown.
func (c *Client) excludesFile(ctx context.Context, op string, f sourceControlFileJSON) (bool, error) {
	if c.scope.excludesSourceFile(f) {
		return true, nil
	}
	if len(c.scope.excludedFolders) == 0 {
		return false, nil
	}
	switch f.Type {
	case "project":
		return c.holdsExcludedFolder(ctx, op, f.ID)
	case "workflow":
		return c.excludesWorkflowFile(ctx, op, f)
	}
	return false, nil
}

// excludesWorkflowFile places both sides of a workflow file: the folder the status reports, which is where a
// pull would put it, and the folder of the workflow the instance holds. A status that reports no folder, a
// folder that cannot be placed, and a workflow that cannot be read count as excluded.
func (c *Client) excludesWorkflowFile(ctx context.Context, op string, f sourceControlFileJSON) (bool, error) {
	folder, reported := folderJSON{ParentFolderID: f.ParentFolderID}.parent()
	if !reported || !validTargetID(f.ID) {
		return true, nil
	}
	if folder != "" {
		project := ""
		if f.Owner != nil {
			project = f.Owner.ProjectID
		}
		inside, err := c.folderInBounds(ctx, op, project, folder)
		if err != nil || !inside {
			return true, err
		}
	}
	local, err := c.fetchWorkflow(ctx, op, f.ID)
	if err != nil {
		if failure, ok := err.(*provider.Error); ok && failure.Class == provider.ClassNotFound {
			return false, nil
		}
		if unplaceable(err) {
			return true, nil
		}
		return true, err
	}
	inside, err := c.inFolderScope(ctx, op, *local)
	return !inside, err
}

// reachableSourceFiles leaves the excluded files out of a status. The folder names of the rest can come
// from Git, where they are unverified and could name an excluded folder, so a folder exclusion drops them.
func (c *Client) reachableSourceFiles(ctx context.Context, op string,
	all []sourceControlFileJSON) ([]sourceControlFileJSON, error) {
	files := all[:0:0]
	for _, f := range all {
		excluded, err := c.excludesFile(ctx, op, f)
		if err != nil {
			return nil, err
		}
		if excluded {
			continue
		}
		if len(c.scope.excludedFolders) > 0 {
			f.FolderPath, f.RemoteFolderPath = nil, nil
		}
		files = append(files, f)
	}
	return files, nil
}

// sourceControlFiles reads GET /source-control/status for one direction.
func (c *Client) sourceControlFiles(ctx context.Context, op, direction string) ([]sourceControlFileJSON, error) {
	var page struct {
		Data []sourceControlFileJSON `json:"data"`
	}
	if err := c.get(ctx, op, "/source-control/status", url.Values{"direction": {direction}}, &page,
		maxResponseBytes); err != nil {
		return nil, permissionNeutral(err)
	}
	return page.Data, nil
}

// refuseExcludedPull stops a pull whose preview touches an excluded object. The preview and the pull are
// two requests, so objects that change in between are not covered: that window is the limit of this check.
func (c *Client) refuseExcludedPull(ctx context.Context, op string) error {
	if !c.scope.hasExclusions() {
		return nil
	}
	files, err := c.sourceControlFiles(ctx, op, "pull")
	if err != nil {
		return err
	}
	for _, f := range files {
		excluded, err := c.excludesFile(ctx, op, f)
		if err != nil {
			return err
		}
		if excluded {
			return invalidRequest(sourceControlOutside)
		}
	}
	return nil
}

// refuseExcludedPush stops a push that names an excluded object. The owner and folder of a named object come
// from the push preview, read only where an exclusion needs them; an object it does not list cannot be placed
// and is refused.
func (c *Client) refuseExcludedPush(ctx context.Context, op string, files []pushFile) error {
	if !c.scope.hasExclusions() {
		return nil
	}
	var status map[pushFile]sourceControlFileJSON
	for _, f := range files {
		if status == nil && c.needsPushPreview(f.Type) {
			listed, err := c.sourceControlFiles(ctx, op, "push")
			if err != nil {
				return err
			}
			status = make(map[pushFile]sourceControlFileJSON, len(listed))
			for _, l := range listed {
				status[pushFile{ID: l.ID, Type: l.Type}] = l
			}
		}
		excluded, err := c.excludesPush(ctx, op, f, status)
		if err != nil {
			return err
		}
		if excluded {
			return invalidRequest(sourceControlOutside)
		}
	}
	return nil
}

func (c *Client) needsPushPreview(fileType string) bool {
	switch fileType {
	case "workflow":
		return len(c.scope.excludedProjects) > 0 || len(c.scope.excludedFolders) > 0
	case "credential", "datatable":
		return len(c.scope.excludedProjects) > 0
	}
	return false
}

// excludesPush is excludesPushFile with the folder exclusions.
func (c *Client) excludesPush(ctx context.Context, op string, f pushFile,
	status map[pushFile]sourceControlFileJSON) (bool, error) {
	if c.scope.excludesPushFile(f, status) {
		return true, nil
	}
	if len(c.scope.excludedFolders) == 0 {
		return false, nil
	}
	switch f.Type {
	case "project":
		return c.holdsExcludedFolder(ctx, op, f.ID)
	case "workflow":
		file, known := status[f]
		if !known {
			return true, nil
		}
		return c.excludesFile(ctx, op, file)
	}
	return false, nil
}

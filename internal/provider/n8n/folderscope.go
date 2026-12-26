package n8n

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// The folder part of the boundary. A folder/FOLDER_ID entry covers the folder and everything below it. Where a
// folder lies is known only from the folder list of its project, read at most once per call. Whatever that list
// cannot place completely, up to the top level, counts as outside a folder target and inside a folder exclusion.

// boundsFolders reports whether a folder is a target or an exclusion.
func (s scope) boundsFolders() bool { return len(s.folders) > 0 || len(s.excludedFolders) > 0 }

// restrictsWorkflows reports whether workflow or folder targets narrow the connection below its projects.
func (s scope) restrictsWorkflows() bool { return len(s.workflows) > 0 || len(s.folders) > 0 }

// needsPlacement reports whether an allowed workflow must be read before it is known to be reachable.
func (s scope) needsPlacement(workflowID string) bool {
	return s.restrictsProjects() || len(s.excludedFolders) > 0 ||
		len(s.folders) > 0 && !contains(s.workflows, workflowID)
}

// admitsChain decides a folder by its complete chain up to the top level.
func (s scope) admitsChain(chain []string) bool {
	listed := len(s.folders) == 0
	for _, id := range chain {
		if contains(s.excludedFolders, id) {
			return false
		}
		listed = listed || contains(s.folders, id)
	}
	return listed
}

// visiblePath cuts the names of ancestors outside the targets off a folder path n8n reported outermost first,
// with or without the folder itself. A path that does not fit the chain is left out.
func (s scope) visiblePath(path, chain []string) []string {
	if len(s.folders) == 0 {
		return path
	}
	outside := len(chain)
	for i, id := range chain {
		if contains(s.folders, id) {
			outside = len(chain) - 1 - i
		}
	}
	if len(path) != len(chain) && len(path) != len(chain)-1 || outside > len(path) {
		return nil
	}
	return path[outside:]
}

// refuseTopLevel refuses an absent folder or the top level where a folder target exists: neither lies in it.
func (s scope) refuseTopLevel(argument, folderID string) error {
	if len(s.folders) > 0 && (folderID == "" || folderID == rootFolderID) {
		return invalidRequest(argument + " is required on this connection and must be the ID of a folder inside " +
			"its targets, not the top level")
	}
	return nil
}

// selectFolderTarget reads the folder a workflow is created in or moved to and refuses the top level locally.
func selectFolderTarget(bound scope, raw json.RawMessage, required bool) (string, error) {
	id, set, err := folderRef("parent_folder_id", raw)
	if err != nil {
		return "", err
	}
	if set || required {
		err = bound.refuseTopLevel("parent_folder_id", id)
	}
	return id, err
}

// selectFolderMove is selectFolderTarget for an update, which keeps the folder when none is given.
func selectFolderMove(resolved *config.Resolved, raw json.RawMessage) (string, error) {
	bound, err := boundScope(resolved)
	if err != nil {
		return "", err
	}
	return selectFolderTarget(bound, raw, false)
}

// ownerProjectID returns the one project that owns the workflow and so holds its folder, "" when n8n reported
// none or more than one.
func (w workflowJSON) ownerProjectID() string {
	owner := ""
	for _, entry := range w.Shared {
		if entry.Role != "workflow:owner" {
			continue
		}
		if !validTargetID(entry.ProjectID) || owner != "" && owner != entry.ProjectID {
			return ""
		}
		owner = entry.ProjectID
	}
	return owner
}

// unplaceable reports a failure that says an object cannot be placed, as opposed to one that ends the call.
func unplaceable(err error) bool {
	failure, ok := err.(*provider.Error)
	return ok && (failure.Class == provider.ClassNotFound || failure.Class == provider.ClassPermission ||
		failure.Class == provider.ClassInvalidResponse)
}

// folderChain returns a folder and its ancestors up to the top level, nil when the project's folder list is
// unreadable or does not place the folder completely.
func (c *Client) folderChain(ctx context.Context, op, projectID, folderID string) ([]string, error) {
	if projectID == "" {
		return nil, nil
	}
	tree, err := c.projectFolderTree(ctx, op, projectID)
	if err != nil {
		if unplaceable(err) {
			return nil, nil
		}
		return nil, err
	}
	return tree.chain(folderID), nil
}

// folderInBounds decides one folder of a project against the folder targets and exclusions.
func (c *Client) folderInBounds(ctx context.Context, op, projectID, folderID string) (bool, error) {
	chain, err := c.folderChain(ctx, op, projectID, folderID)
	return chain != nil && c.scope.admitsChain(chain), err
}

// folderArgument is a folder ID a caller gave, with the name of its argument for the refusal.
type folderArgument struct{ name, id string }

// requireFolders refuses a folder argument outside the boundary before the request it belongs to. An absent
// one and the top level are decided by refuseTopLevel. Outside and excluded read the same.
func (c *Client) requireFolders(ctx context.Context, op, projectID string, arguments ...folderArgument) error {
	if !c.scope.boundsFolders() {
		return nil
	}
	for _, a := range arguments {
		if a.id == "" || a.id == rootFolderID {
			continue
		}
		inside, err := c.folderInBounds(ctx, op, projectID, a.id)
		if err != nil {
			return err
		}
		if !inside {
			return invalidRequest(a.name + " is outside the targets of this connection")
		}
	}
	return nil
}

// requireFolderMove refuses to move a workflow within a project the connection does not reach: the folder and the
// top level belong to the owning project, while the workflow is reachable through any project it is shared into.
// An empty folderID asks for no move.
func (c *Client) requireFolderMove(ctx context.Context, op string, w workflowJSON, folderID string) error {
	owner := w.ownerProjectID()
	if folderID != "" && c.scope.restrictsProjects() && (owner == "" || !c.scope.reachesProject(owner)) {
		return invalidRequest("parent_folder_id is outside the targets of this connection")
	}
	return c.requireFolders(ctx, op, owner, folderArgument{"parent_folder_id", folderID})
}

// inFolderScope decides the folder part of the boundary for a workflow that passed allowsWorkflow. The folder
// list is read only when the workflow lies in a folder and that folder decides.
func (c *Client) inFolderScope(ctx context.Context, op string, w workflowJSON) (bool, error) {
	named := len(c.scope.folders) == 0 || contains(c.scope.workflows, w.ID)
	if named && len(c.scope.excludedFolders) == 0 {
		return true, nil
	}
	folder := w.parentFolder()
	switch {
	case folder == nil:
		return false, nil
	case folder.TopLevel:
		return named, nil
	}
	chain, err := c.folderChain(ctx, op, w.ownerProjectID(), folder.ID)
	if chain == nil || err != nil {
		return false, err
	}
	bound := c.scope
	if named {
		bound.folders = nil
	}
	return bound.admitsChain(chain), nil
}

// verifyWorkflowFolder turns inFolderScope into a refusal, worded like any other object outside the targets.
func (c *Client) verifyWorkflowFolder(ctx context.Context, op string, w workflowJSON, refusal string) error {
	inside, err := c.inFolderScope(ctx, op, w)
	if err != nil {
		return err
	}
	if !inside {
		return invalidRequest(refusal)
	}
	return nil
}

// verifyFolderPlacement holds a re-read workflow to the folder boundary after a change was sent. wanted is the
// folder the change named, already proven by requireFolders.
func (c *Client) verifyFolderPlacement(ctx context.Context, op string, w workflowJSON, wanted string) error {
	if folder := w.parentFolder(); wanted != "" && folder != nil && folder.ID == wanted {
		return nil
	}
	if inside, err := c.inFolderScope(ctx, op, w); err != nil || !inside {
		return &provider.Error{Class: provider.ClassProviderError, Op: op,
			Message: "the result could not be confirmed inside the targets of this connection; the change " +
				"already took effect, check it in n8n"}
	}
	return nil
}

// reachesWorkflow applies the whole boundary to a workflow n8n listed.
func (c *Client) reachesWorkflow(ctx context.Context, op string, w workflowJSON) (bool, error) {
	if !c.scope.allowsWorkflow(w.ID) || !c.scope.allowsAnyProject(w.projectIDs()) {
		return false, nil
	}
	return c.inFolderScope(ctx, op, w)
}

// workflowReachable proves through the workflow itself that it is reachable. A workflow that n8n does not
// return, refuses, or answers for another ID cannot be placed and counts as unreachable; any other failure
// ends the call instead of silently emptying the page.
func (c *Client) workflowReachable(ctx context.Context, op, workflowID string) (bool, error) {
	if !validTargetID(workflowID) {
		return false, nil
	}
	workflow, err := c.fetchWorkflow(ctx, op, workflowID)
	if err != nil {
		if unplaceable(err) {
			return false, nil
		}
		return false, err
	}
	return c.reachesWorkflow(ctx, op, *workflow)
}

// checkExecutionScope applies the boundary to the workflow an execution reports; an execution carries neither
// project nor folder. The workflow is read only when its ID alone does not decide.
func (c *Client) checkExecutionScope(ctx context.Context, op string, raw executionJSON) error {
	const outside = "execution_id belongs to a workflow outside the targets of this connection"
	if !c.scope.allowsWorkflow(raw.WorkflowID) {
		return invalidRequest(outside)
	}
	if !c.scope.needsPlacement(raw.WorkflowID) {
		return nil
	}
	workflow, err := c.fetchWorkflow(ctx, op, raw.WorkflowID)
	if err != nil {
		return err
	}
	if err := c.verifyWorkflowProject(workflow); err != nil {
		return err
	}
	return c.verifyWorkflowFolder(ctx, op, *workflow, outside)
}

// listedFolder converts one row of a folder list, or reports that it lies outside the boundary.
func (c *Client) listedFolder(ctx context.Context, op, projectID string, f folderJSON) (Folder, bool, error) {
	if !c.scope.boundsFolders() {
		return summarizeFolder(f), true, nil
	}
	chain, err := c.folderChain(ctx, op, projectID, f.ID)
	if err != nil || chain == nil || !c.scope.admitsChain(chain) {
		return Folder{}, false, err
	}
	f.Path = c.scope.visiblePath(f.Path, chain)
	return summarizeFolder(f), true, nil
}

// refuseExcludedInProject stops a change of a project that owns an excluded workflow, that holds an excluded
// folder, or whose folders cannot be read, with shared also of one an excluded workflow or one from an excluded
// folder is shared into. The refusal ends with the consequence and names neither object.
func (c *Client) refuseExcludedInProject(ctx context.Context, op, projectID string, shared bool,
	consequence string) error {
	held, err := c.holdsExcludedWorkflow(ctx, op, projectID, shared)
	if err == nil && !held {
		held, err = c.holdsExcludedFolder(ctx, op, projectID)
	}
	if err == nil && !held && shared {
		held, err = c.sharesFromExcludedFolder(ctx, op, projectID)
	}
	if err == nil && held {
		err = invalidRequest("the project holds objects outside the targets of this connection, or that " +
			"cannot be checked, so " + consequence)
	}
	return err
}

// sharedInto reports whether the workflow is owned by or shared into the project, or may be because a share
// names no project.
func (w workflowJSON) sharedInto(projectID string) bool {
	for _, entry := range w.Shared {
		if id := entry.project(); id == "" || id == projectID {
			return true
		}
	}
	return false
}

// holdsExcludedWorkflow reports whether a project owns an excluded workflow, with shared also whether one is
// shared into it. Each excluded workflow is read once. One that n8n does not know cannot lie in the project;
// one that reports no owner at all cannot be placed and counts as held.
func (c *Client) holdsExcludedWorkflow(ctx context.Context, op, projectID string, shared bool) (bool, error) {
	for _, workflowID := range c.scope.excludedWorkflows {
		workflow, err := c.fetchWorkflow(ctx, op, workflowID)
		if err != nil {
			if failure, ok := err.(*provider.Error); ok && failure.Class == provider.ClassNotFound {
				continue
			}
			return false, err
		}
		owners, placed := workflow.ownerProjectIDs()
		if !placed || contains(owners, projectID) || shared && workflow.sharedInto(projectID) {
			return true, nil
		}
	}
	return false, nil
}

// holdsExcludedFolder reports whether a project holds an excluded folder, or may because its folders cannot be
// read completely.
func (c *Client) holdsExcludedFolder(ctx context.Context, op, projectID string) (bool, error) {
	if len(c.scope.excludedFolders) == 0 {
		return false, nil
	}
	tree, err := c.projectFolderTree(ctx, op, projectID)
	if err != nil {
		if unplaceable(err) {
			return true, nil
		}
		return false, err
	}
	for _, id := range c.scope.excludedFolders {
		if _, held := tree[id]; held {
			return true, nil
		}
	}
	return false, nil
}

// maxSharedLookupPages bounds the workflow pages read to place what is shared into one project. The pages are
// small because n8n sends every workflow whole, and a page over the response limit refuses the call.
const (
	maxSharedLookupPages = 200
	sharedLookupLimit    = 25
)

// sharesFromExcludedFolder reports whether a workflow another project owns is shared into the project out of an
// excluded folder, or may be because it cannot be placed or the list cannot be read to its end. Workflows the
// project owns are left to holdsExcludedFolder.
func (c *Client) sharesFromExcludedFolder(ctx context.Context, op, projectID string) (bool, error) {
	if len(c.scope.excludedFolders) == 0 {
		return false, nil
	}
	query := url.Values{"projectId": {projectID}, "includeParentFolder": {"true"},
		"excludePinnedData": {"true"}, "limit": {strconv.Itoa(sharedLookupLimit)}}
	for i := 0; i < maxSharedLookupPages; i++ {
		var page workflowsPageJSON
		if err := c.get(ctx, op, "/workflows", query, &page, maxResponseBytes); err != nil {
			if unplaceable(err) {
				return true, nil
			}
			return false, err
		}
		if page.Data == nil {
			return true, nil
		}
		for _, w := range page.Data {
			if w.ownerProjectID() == projectID || len(w.Shared) > 0 && !w.sharedInto(projectID) {
				continue
			}
			if inside, err := c.inFolderScope(ctx, op, w); err != nil || !inside {
				return err == nil, err
			}
		}
		if page.NextCursor == "" {
			return false, nil
		}
		query.Set("cursor", page.NextCursor)
	}
	return true, nil
}

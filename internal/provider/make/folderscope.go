package makeapi

import (
	"context"
	"net/url"
	"slices"
	"strconv"
)

// folderTree is the bound team's folder tree as one read answered it.
type folderTree struct {
	nodes   map[int64]folderJSON
	parents map[int64]int64 // folder to parent, 0 for a top-level folder
	order   []int64         // as Make listed them, a parent before its children
	// truncated marks a tree nested deeper than is followed: a folder it lacks may still exist.
	truncated bool
}

// readFolderTree reads the folder tree of the bound team and keeps its parents on the client, so the boundary
// checks that follow judge the same answer.
func (c *Client) readFolderTree(ctx context.Context, op string) (*folderTree, error) {
	query := url.Values{"teamId": {strconv.FormatInt(c.scope.teamID, 10)}, "childrenDepth": {"all"}}
	var answer struct {
		Folders []folderJSON `json:"scenariosFolders"`
	}
	if err := c.get(ctx, op, "/scenarios-folders", query, &answer, needRead); err != nil {
		return nil, err
	}
	tree := &folderTree{nodes: map[int64]folderJSON{}, parents: map[int64]int64{}}
	var walk func(folders []folderJSON, parent int64, depth int)
	walk = func(folders []folderJSON, parent int64, depth int) {
		for _, f := range folders {
			if _, seen := tree.nodes[f.ID]; seen || f.ID <= 0 || (f.TeamID != 0 && f.TeamID != c.scope.teamID) {
				continue
			}
			tree.nodes[f.ID], tree.parents[f.ID] = f, parent
			tree.order = append(tree.order, f.ID)
			if depth < maxFolderDepth {
				walk(f.Children, f.ID, depth+1)
			} else if len(f.Children) > 0 {
				tree.truncated = true
			}
		}
	}
	walk(answer.Folders, 0, 0)
	c.parents = tree.parents
	return tree, nil
}

// folderParents reads the folder tree once per client and keeps each folder's parent. It is the only extra
// read a folder target ever costs a call.
func (c *Client) folderParents(ctx context.Context, op string) (map[int64]int64, error) {
	if c.parents == nil {
		if _, err := c.readFolderTree(ctx, op); err != nil {
			return nil, err
		}
	}
	return c.parents, nil
}

// inListedFolder reports whether the folder is a listed folder or lies below one, judged by the bound
// team's own folder tree; a folder that tree does not hold, such as one of another team, never counts.
func (c *Client) inListedFolder(ctx context.Context, op string, folderID int64) (bool, error) {
	if slices.Contains(c.scope.folders, folderID) {
		return true, nil
	}
	if folderID == 0 || len(c.scope.folders) == 0 {
		return false, nil
	}
	parents, err := c.folderParents(ctx, op)
	if err != nil {
		return false, err
	}
	seen := map[int64]bool{}
	for id := folderID; id != 0 && !seen[id]; id = parents[id] {
		if _, known := parents[id]; !known {
			return false, nil
		}
		if slices.Contains(c.scope.folders, id) {
			return true, nil
		}
		seen[id] = true
	}
	return false, nil
}

// inExcludedFolder reports whether the folder is an excluded folder or lies below one. The tree is read only
// when a folder is excluded. A folder the tree does not hold, or a chain that does not end at the top, counts as
// excluded, since the exclusion could sit in the part that cannot be followed.
func (c *Client) inExcludedFolder(ctx context.Context, op string, folderID int64) (bool, error) {
	if folderID == 0 || len(c.scope.excludedFolders) == 0 {
		return false, nil
	}
	if slices.Contains(c.scope.excludedFolders, folderID) {
		return true, nil
	}
	parents, err := c.folderParents(ctx, op)
	if err != nil {
		return false, err
	}
	seen := map[int64]bool{}
	for id := folderID; id != 0; id = parents[id] {
		if _, known := parents[id]; !known || seen[id] || slices.Contains(c.scope.excludedFolders, id) {
			return true, nil
		}
		seen[id] = true
	}
	return false, nil
}

// scenarioExcluded reports whether a scenario Make reported is excluded itself or filed in an excluded
// folder or below one. An exclusion wins over every target.
func (c *Client) scenarioExcluded(ctx context.Context, op string, s scenarioJSON) (bool, error) {
	if c.scope.excludesScenario(s.ID) {
		return true, nil
	}
	return c.inExcludedFolder(ctx, op, s.FolderID)
}

// scenarioIDExcluded is scenarioExcluded for a scenario known only by its ID, as a hook reports it. The
// scenario's folder is read once per client and only when a folder is excluded.
func (c *Client) scenarioIDExcluded(ctx context.Context, op string, scenarioID int64) (bool, error) {
	if c.scope.excludesScenario(scenarioID) {
		return true, nil
	}
	if len(c.scope.excludedFolders) == 0 {
		return false, nil
	}
	folderID, known := c.scenarioFolders[scenarioID]
	if !known {
		scenario, err := c.fetchScenario(ctx, op, scenarioID)
		if err != nil {
			return false, err
		}
		folderID = scenario.FolderID
		if c.scenarioFolders == nil {
			c.scenarioFolders = map[int64]int64{}
		}
		c.scenarioFolders[scenarioID] = folderID
	}
	return c.inExcludedFolder(ctx, op, folderID)
}

// scenarioInScope applies the exclusions, then the scenario and folder allow-list, to a scenario Make
// reported. The folder tree is read only when an exclusion needs it, or when the scenario has a folder, a
// folder target exists, and the folder is not listed itself.
func (c *Client) scenarioInScope(ctx context.Context, op string, s scenarioJSON) (bool, error) {
	excluded, err := c.scenarioExcluded(ctx, op, s)
	if err != nil || excluded {
		return false, err
	}
	if c.scope.allowsScenario(s) {
		return true, nil
	}
	return c.inListedFolder(ctx, op, s.FolderID)
}

// checkFolderMove keeps a scenario inside a folder allow-list: a scenario that is in scope only through its
// folders may move only into a listed folder or one below it, never out of folders, before the change is sent.
func (c *Client) checkFolderMove(ctx context.Context, op string, scenario *scenarioJSON, folderID *int64,
	clearFolder bool) error {
	if folderID != nil {
		excluded, err := c.inExcludedFolder(ctx, op, *folderID)
		if err != nil {
			return err
		}
		if excluded {
			return invalidRequest("the new folder is outside the targets of this connection")
		}
	}
	if len(c.scope.folders) == 0 || c.scope.listsScenario(scenario.ID) {
		return nil
	}
	if clearFolder {
		return invalidRequest("the new folder is outside the targets of this connection")
	}
	if folderID == nil {
		return nil
	}
	ok, err := c.inListedFolder(ctx, op, *folderID)
	if err != nil {
		return err
	}
	if !ok {
		return invalidRequest("the new folder is outside the targets of this connection")
	}
	return nil
}

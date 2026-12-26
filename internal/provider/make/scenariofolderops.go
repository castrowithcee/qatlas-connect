package makeapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// ScenarioFolder is the stable view of one scenario folder.
type ScenarioFolder struct {
	ID                           int64  `json:"id"`
	Name                         string `json:"name"`
	Path                         string `json:"path"`
	ParentID                     int64  `json:"parent_id,omitempty"`
	Position                     *int64 `json:"position,omitempty"`
	ScenariosTotal               *int64 `json:"scenarios_total,omitempty"`
	ScenariosSubtreeTotal        *int64 `json:"scenarios_subtree_total,omitempty"`
	ScenariosDeleted             *int64 `json:"scenarios_deleted,omitempty"`
	ScenariosDeletedSubtreeTotal *int64 `json:"scenarios_deleted_subtree_total,omitempty"`
	HasChildren                  *bool  `json:"has_children,omitempty"`
}

// ScenarioFoldersPage is every reachable folder of the bound team.
type ScenarioFoldersPage struct {
	TeamID    int64            `json:"team_id"`
	Folders   []ScenarioFolder `json:"folders"`
	Count     int              `json:"count"`
	Truncated bool             `json:"truncated"`
}

// ScenarioFolderResult is a created or changed folder.
type ScenarioFolderResult struct {
	TeamID int64          `json:"team_id"`
	Folder ScenarioFolder `json:"folder"`
}

// ScenarioFolderDeletion confirms a deleted folder.
type ScenarioFolderDeletion struct {
	TeamID   int64 `json:"team_id"`
	FolderID int64 `json:"folder_id"`
	Deleted  bool  `json:"deleted"`
}

type folderArguments struct {
	FolderID    int64  `json:"folder_id"`
	ParentID    int64  `json:"parent_id"`
	Name        string `json:"name"`
	ClearParent bool   `json:"clear_parent"`
}

// errFolderRefused is the one refusal for a folder that is unknown, of another team, outside the targets,
// excluded, or holding what must stay: none of these cases can be told apart.
func errFolderRefused() error {
	return invalidRequest("the folder is outside the targets of this connection")
}

// folderInput reads the arguments and the scope and refuses what needs no request to refuse.
func folderInput(resolved *config.Resolved, raw json.RawMessage, op string) (folderArguments, scope, error) {
	var input folderArguments
	if err := json.Unmarshal(raw, &input); err != nil {
		return input, scope{}, providerError(op, "the validated arguments could not be read")
	}
	bound, err := boundScope(resolved)
	if err != nil {
		return input, bound, err
	}
	if bound.scenariosOnly() {
		return input, bound, invalidRequest("this connection targets single scenarios and no folder")
	}
	if strings.ContainsFunc(input.Name, unicode.IsControl) {
		return input, bound, invalidRequest("name must not contain control characters")
	}
	return input, bound, nil
}

// openFolderTree opens the client and reads the team's folders, against which every argument is judged.
func openFolderTree(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, op string) (*Client, *folderTree, error) {
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return nil, nil, err
	}
	tree, err := client.readFolderTree(ctx, op)
	if err != nil {
		return nil, nil, err
	}
	return client, tree, nil
}

// reachableFolder reports whether the folder is one of the team's, not excluded, and inside the folder targets.
func (c *Client) reachableFolder(ctx context.Context, op string, tree *folderTree, id int64) (bool, error) {
	if _, known := tree.nodes[id]; !known {
		return false, nil
	}
	excluded, err := c.inExcludedFolder(ctx, op, id)
	if err != nil || excluded {
		return false, err
	}
	if len(c.scope.folders) == 0 {
		return true, nil
	}
	return c.inListedFolder(ctx, op, id)
}

func (c *Client) requireFolder(ctx context.Context, op string, tree *folderTree, id int64) error {
	ok, err := c.reachableFolder(ctx, op, tree, id)
	if err == nil && !ok {
		return errFolderRefused()
	}
	return err
}

// under reports whether the folder is root or lies below it.
func (t *folderTree) under(id, root int64) bool {
	for ; id != 0; id = t.parents[id] {
		if id == root {
			return true
		}
	}
	return false
}

// mayHold reports whether the subtree of root holds the folder, or could, in a tree that was cut off.
func (t *folderTree) mayHold(root, id int64) bool {
	if _, known := t.nodes[id]; !known {
		return t.truncated
	}
	return t.under(id, root)
}

// holdsExcluded reports whether an excluded folder or an excluded scenario sits in the folder or below it.
// Each excluded scenario is read for its folder; one Make no longer holds sits nowhere.
func (c *Client) holdsExcluded(ctx context.Context, op string, tree *folderTree, id int64) (bool, error) {
	if slices.ContainsFunc(c.scope.excludedFolders, func(f int64) bool { return tree.mayHold(id, f) }) {
		return true, nil
	}
	for _, scenarioID := range c.scope.excludedScenarios {
		scenario, err := c.fetchScenario(ctx, op, scenarioID)
		var failure *provider.Error
		if errors.As(err, &failure) && failure.Class == provider.ClassNotFound {
			continue
		}
		if err != nil {
			return false, err
		}
		if scenario.FolderID != 0 && tree.mayHold(id, scenario.FolderID) {
			return true, nil
		}
	}
	return false, nil
}

// folderView shapes a folder below parent. Under a folder target neither a parent nor a name outside the
// targets is shown, so Make's own path, which names every ancestor, is rebuilt. With exclusions the counts are
// left out, because they include what is excluded.
func (c *Client) folderView(ctx context.Context, op string, tree *folderTree, f folderJSON,
	parent int64) (ScenarioFolder, error) {
	view := ScenarioFolder{ID: f.ID, Name: bounded(f.Name), Path: bounded(f.Path), ParentID: parent,
		Position: f.Position}
	if len(c.scope.excludedFolders) == 0 && len(c.scope.excludedScenarios) == 0 {
		view.ScenariosTotal, view.ScenariosSubtreeTotal = f.ScenariosTotal, f.ScenariosSubtreeTotal
		view.ScenariosDeleted, view.ScenariosDeletedSubtreeTotal = f.ScenariosDeleted, f.ScenariosDeletedSubtreeTotal
		view.HasChildren = f.HasChildren
	}
	if len(c.scope.folders) == 0 {
		return view, nil
	}
	names := []string{f.Name}
	for id := parent; id != 0; id = tree.parents[id] {
		ok, err := c.inListedFolder(ctx, op, id)
		if err != nil {
			return ScenarioFolder{}, err
		}
		if !ok {
			break
		}
		names = append(names, tree.nodes[id].Name)
	}
	if len(names) == 1 {
		view.ParentID = 0
	}
	slices.Reverse(names)
	view.Path = bounded(strings.Join(names, "/"))
	return view, nil
}

func invokeScenarioFoldersList(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "list scenario folders"
	input, _, err := folderInput(resolved, raw, op)
	if err != nil {
		return nil, err
	}
	client, tree, err := openFolderTree(ctx, resolved, secrets, red, op)
	if err != nil {
		return nil, err
	}
	if input.ParentID != 0 {
		if err := client.requireFolder(ctx, op, tree, input.ParentID); err != nil {
			return nil, err
		}
	}
	page := &ScenarioFoldersPage{TeamID: client.scope.teamID, Folders: []ScenarioFolder{}, Truncated: tree.truncated}
	for _, id := range tree.order {
		if input.ParentID != 0 && (id == input.ParentID || !tree.under(id, input.ParentID)) {
			continue
		}
		ok, err := client.reachableFolder(ctx, op, tree, id)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		view, err := client.folderView(ctx, op, tree, tree.nodes[id], tree.parents[id])
		if err != nil {
			return nil, err
		}
		page.Folders = append(page.Folders, view)
	}
	page.Count = len(page.Folders)
	return page, nil
}

// changeFolder sends the one changing request and shapes the folder Make answers with. wantID is the changed
// folder, or 0 for a new one.
func (c *Client) changeFolder(ctx context.Context, op, method, path string, body map[string]any,
	tree *folderTree, wantID, parent int64) (any, error) {
	var answer struct {
		Folder folderJSON `json:"scenarioFolder"`
	}
	if err := c.change(ctx, op, method, path, nil, body, &answer, needFolderWrite, folderUncertain); err != nil {
		return nil, err
	}
	f := answer.Folder
	if f.ID <= 0 || (wantID != 0 && f.ID != wantID) || (f.TeamID != 0 && f.TeamID != c.scope.teamID) {
		return nil, invalidResponse(op, "Make did not confirm the folder"+folderUncertain)
	}
	view, err := c.folderView(ctx, op, tree, f, parent)
	if err != nil {
		return nil, err
	}
	return &ScenarioFolderResult{TeamID: c.scope.teamID, Folder: view}, nil
}

func invokeScenarioFoldersCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "create scenario folder"
	input, bound, err := folderInput(resolved, raw, op)
	if err != nil {
		return nil, err
	}
	if input.ParentID == 0 && len(bound.folders) > 0 {
		return nil, errFolderRefused()
	}
	client, tree, err := openFolderTree(ctx, resolved, secrets, red, op)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"name": input.Name, "teamId": client.scope.teamID}
	if input.ParentID != 0 {
		if err := client.requireFolder(ctx, op, tree, input.ParentID); err != nil {
			return nil, err
		}
		body["parentId"] = input.ParentID
	}
	return client.changeFolder(ctx, op, http.MethodPost, "/scenarios-folders", body, tree, 0, input.ParentID)
}

// checkFolderChange judges an update before it is sent. A move carries the whole subtree with it, so a folder
// holding anything excluded stays where it is.
func (c *Client) checkFolderChange(ctx context.Context, op string, tree *folderTree, input folderArguments) error {
	if err := c.requireFolder(ctx, op, tree, input.FolderID); err != nil {
		return err
	}
	if input.ParentID == 0 && !input.ClearParent {
		return nil
	}
	if input.ParentID != 0 {
		if err := c.requireFolder(ctx, op, tree, input.ParentID); err != nil {
			return err
		}
		if tree.under(input.ParentID, input.FolderID) {
			return invalidRequest("a folder cannot be moved into itself or one of its subfolders")
		}
	}
	held, err := c.holdsExcluded(ctx, op, tree, input.FolderID)
	if err == nil && held {
		return errFolderRefused()
	}
	return err
}

func invokeScenarioFoldersUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "update scenario folder"
	input, bound, err := folderInput(resolved, raw, op)
	if err != nil {
		return nil, err
	}
	switch {
	case input.ParentID != 0 && input.ClearParent:
		return nil, invalidRequest("parent_id and clear_parent cannot both be set")
	case input.Name == "" && input.ParentID == 0 && !input.ClearParent:
		return nil, invalidRequest("update needs at least one of name, parent_id, or clear_parent to change")
	case input.ClearParent && len(bound.folders) > 0:
		return nil, errFolderRefused()
	}
	client, tree, err := openFolderTree(ctx, resolved, secrets, red, op)
	if err != nil {
		return nil, err
	}
	if err := client.checkFolderChange(ctx, op, tree, input); err != nil {
		return nil, err
	}
	body, parent := map[string]any{}, tree.parents[input.FolderID]
	if input.Name != "" {
		body["name"] = input.Name
	}
	if input.ParentID != 0 {
		body["parentId"], parent = input.ParentID, input.ParentID
	}
	if input.ClearParent {
		body["parentId"], parent = nil, 0
	}
	path := "/scenarios-folders/" + strconv.FormatInt(input.FolderID, 10)
	return client.changeFolder(ctx, op, http.MethodPatch, path, body, tree, input.FolderID, parent)
}

// checkFolderDeletion judges a deletion before it is sent. Subfolders go with the folder and every scenario in
// them moves to its parent: a targeted folder among them would disappear and its scenarios leave the targets.
func (c *Client) checkFolderDeletion(ctx context.Context, op string, tree *folderTree, id int64) error {
	if err := c.requireFolder(ctx, op, tree, id); err != nil {
		return err
	}
	if slices.ContainsFunc(c.scope.folders, func(f int64) bool { return tree.mayHold(id, f) }) {
		return errFolderRefused()
	}
	held, err := c.holdsExcluded(ctx, op, tree, id)
	if err == nil && held {
		return errFolderRefused()
	}
	return err
}

func invokeScenarioFoldersDelete(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "delete scenario folder"
	input, _, err := folderInput(resolved, raw, op)
	if err != nil {
		return nil, err
	}
	client, tree, err := openFolderTree(ctx, resolved, secrets, red, op)
	if err != nil {
		return nil, err
	}
	if err := client.checkFolderDeletion(ctx, op, tree, input.FolderID); err != nil {
		return nil, err
	}
	var answer struct {
		FolderID int64 `json:"scenarioFolder"`
	}
	path := "/scenarios-folders/" + strconv.FormatInt(input.FolderID, 10)
	if err := client.change(ctx, op, http.MethodDelete, path, nil, nil, &answer, needFolderWrite,
		folderUncertain); err != nil {
		return nil, err
	}
	if answer.FolderID != input.FolderID {
		return nil, invalidResponse(op, "Make did not confirm the deletion"+folderUncertain)
	}
	return &ScenarioFolderDeletion{TeamID: client.scope.teamID, FolderID: input.FolderID, Deleted: true}, nil
}

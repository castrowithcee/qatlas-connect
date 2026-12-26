package n8n

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

type folderArguments struct {
	ProjectID        string          `json:"project_id"`
	FolderID         string          `json:"folder_id"`
	Name             *string         `json:"name"`
	ParentFolderID   json.RawMessage `json:"parent_folder_id"`
	TransferToFolder json.RawMessage `json:"transfer_to_folder_id"`
	Tags             []string        `json:"tags"`
	ExcludeFolderID  string          `json:"exclude_folder_id"`
	Sort             string          `json:"sort"`
	Skip             int             `json:"skip"`
	Limit            int             `json:"limit"`
}

// folderCall is one folder tool call that passed every local check.
type folderCall struct {
	input  folderArguments
	client *Client
}

// openFolders reads the arguments, applies the binding and the given checks, and only then resolves the key.
func openFolders(ctx context.Context, op string, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage, check func(scope, folderArguments) error) (folderCall, error) {
	var input folderArguments
	if err := json.Unmarshal(raw, &input); err != nil {
		return folderCall{}, providerError(op, "the validated arguments could not be read")
	}
	bound, err := selectFolders(resolved, input.ProjectID)
	if err != nil {
		return folderCall{}, err
	}
	if err := check(bound, input); err != nil {
		return folderCall{}, err
	}
	client, err := Open(ctx, resolved, secrets, red)
	if err != nil {
		return folderCall{}, err
	}
	return folderCall{input: input, client: client}, nil
}

// folderError replaces the generic 403 message with the license, scope, and role hint.
func folderError(err error) error {
	if failure, ok := err.(*provider.Error); ok && failure.Class == provider.ClassPermission {
		failure.Message = folderPermissionMessage
	}
	return err
}

func validFolderID(name, id string) error {
	if !validTargetID(id) || id == rootFolderID {
		return invalidRequest(name + " must be a usable n8n folder identifier")
	}
	return nil
}

// folderRef reads an optional folder reference: absent is unset, null is the top level, which n8n names "0".
func folderRef(name string, raw json.RawMessage) (id string, set bool, err error) {
	if len(raw) == 0 {
		return "", false, nil
	}
	if string(raw) == "null" {
		return rootFolderID, true, nil
	}
	if json.Unmarshal(raw, &id) != nil || !validTargetID(id) {
		return "", false, invalidRequest(name + " must be a usable n8n folder identifier or null")
	}
	return id, true, nil
}

func validFolderName(name string) error {
	if strings.TrimSpace(name) == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxFolderNameLength ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return invalidRequest("name must be 1 to " + strconv.Itoa(maxFolderNameLength) +
			" characters without control characters")
	}
	return nil
}

func foldersPath(projectID string, folderID ...string) string {
	path := "/projects/" + url.PathEscape(projectID) + "/folders"
	for _, id := range folderID {
		path += "/" + url.PathEscape(id)
	}
	return path
}

type folderJSON struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	ParentFolderID json.RawMessage `json:"parentFolderId"`
	ParentFolder   json.RawMessage `json:"parentFolder"`
	CreatedAt      string          `json:"createdAt"`
	UpdatedAt      string          `json:"updatedAt"`
	HomeProject    *struct {
		ID string `json:"id"`
	} `json:"homeProject"`
	Tags            []FolderTag `json:"tags"`
	Path            []string    `json:"path"`
	WorkflowCount   *int        `json:"workflowCount"`
	SubFolderCount  *int        `json:"subFolderCount"`
	TotalWorkflows  *int        `json:"totalWorkflows"`
	TotalSubFolders *int        `json:"totalSubFolders"`
}

// parent returns the parent folder ID as n8n reports it, "" for the top level, and whether it reported one.
func (f folderJSON) parent() (id string, reported bool) {
	if len(f.ParentFolder) > 0 {
		var parent *struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(f.ParentFolder, &parent) != nil || parent != nil && !validTargetID(parent.ID) {
			return "", false
		}
		if parent == nil {
			return "", true
		}
		return parent.ID, true
	}
	if len(f.ParentFolderID) == 0 {
		return "", false
	}
	var parent *string
	if json.Unmarshal(f.ParentFolderID, &parent) != nil || parent != nil && !validTargetID(*parent) {
		return "", false
	}
	if parent == nil {
		return "", true
	}
	return *parent, true
}

// FolderTag is one tag of a folder.
type FolderTag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Folder is the stable Qatlas view of one folder. Name, path, and tag names are untrusted data.
type Folder struct {
	ID              string      `json:"id"`
	Name            string      `json:"name"`
	ParentFolderID  string      `json:"parent_folder_id,omitempty"`
	CreatedAt       string      `json:"created_at,omitempty"`
	UpdatedAt       string      `json:"updated_at,omitempty"`
	Path            []string    `json:"path,omitempty"`
	Tags            []FolderTag `json:"tags,omitempty"`
	WorkflowCount   *int        `json:"workflow_count,omitempty"`
	SubFolderCount  *int        `json:"sub_folder_count,omitempty"`
	TotalWorkflows  *int        `json:"total_workflows,omitempty"`
	TotalSubFolders *int        `json:"total_sub_folders,omitempty"`
}

func summarizeFolder(f folderJSON) Folder {
	parent, _ := f.parent()
	out := Folder{ID: f.ID, Name: cappedTextN(f.Name, maxFolderNameLength), ParentFolderID: parent,
		CreatedAt: bounded(f.CreatedAt), UpdatedAt: bounded(f.UpdatedAt), Path: cappedPath(f.Path),
		WorkflowCount: f.WorkflowCount, SubFolderCount: f.SubFolderCount,
		TotalWorkflows: f.TotalWorkflows, TotalSubFolders: f.TotalSubFolders}
	for _, tag := range f.Tags {
		if len(out.Tags) == maxFolderTags {
			break
		}
		out.Tags = append(out.Tags, FolderTag{ID: cappedText(tag.ID), Name: cappedText(tag.Name)})
	}
	return out
}

// summarizeFolderCore keeps the members every single-folder answer of n8n carries.
func summarizeFolderCore(f folderJSON) Folder {
	full := summarizeFolder(f)
	return Folder{ID: full.ID, Name: full.Name, ParentFolderID: full.ParentFolderID, CreatedAt: full.CreatedAt,
		UpdatedAt: full.UpdatedAt}
}

// FoldersPage is one page of folders.
type FoldersPage struct {
	Folders []Folder `json:"folders"`
	Count   int      `json:"count"`
	Total   int      `json:"total"`
	HasMore bool     `json:"has_more"`
	// NextSkip counts the rows n8n sent, also those outside the boundary.
	NextSkip int `json:"next_skip,omitempty"`
}

// FolderDeleted is what folders.delete reports.
type FolderDeleted struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

type foldersPageJSON struct {
	Count *int         `json:"count"`
	Data  []folderJSON `json:"data"`
}

// folderListSelect names every member the list gives out; without select n8n reports no path.
const folderListSelect = `["id","name","createdAt","updatedAt","project","tags","parentFolder",` +
	`"workflowCount","subFolderCount","path"]`

func checkFolderList(_ scope, input folderArguments) error {
	if input.ExcludeFolderID != "" {
		if err := validFolderID("exclude_folder_id", input.ExcludeFolderID); err != nil {
			return err
		}
	}
	_, _, err := folderRef("parent_folder_id", input.ParentFolderID)
	return err
}

func folderListQuery(input folderArguments) (url.Values, error) {
	filter := map[string]any{}
	if parent, set, _ := folderRef("parent_folder_id", input.ParentFolderID); set {
		filter["parentFolderId"] = parent
	}
	if input.Name != nil {
		filter["name"] = *input.Name
	}
	if len(input.Tags) > 0 {
		filter["tags"] = input.Tags
	}
	if input.ExcludeFolderID != "" {
		filter["excludeFolderIdAndDescendants"] = input.ExcludeFolderID
	}
	limit := input.Limit
	if limit == 0 {
		limit = defaultListLimit
	}
	query := url.Values{"select": {folderListSelect}, "skip": {strconv.Itoa(input.Skip)}, "take": {strconv.Itoa(limit)}}
	if input.Sort != "" {
		query.Set("sortBy", input.Sort)
	}
	if len(filter) > 0 {
		encoded, err := json.Marshal(filter)
		if err != nil {
			return nil, providerError("list folders", "the request could not be built")
		}
		query.Set("filter", string(encoded))
	}
	return query, nil
}

func invokeFoldersList(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "list folders"
	call, err := openFolders(ctx, op, resolved, secrets, red, raw, checkFolderList)
	if err != nil {
		return nil, err
	}
	parent, _, _ := folderRef("parent_folder_id", call.input.ParentFolderID)
	if err := call.client.requireFolders(ctx, op, call.input.ProjectID, folderArgument{"parent_folder_id", parent},
		folderArgument{"exclude_folder_id", call.input.ExcludeFolderID}); err != nil {
		return nil, err
	}
	query, err := folderListQuery(call.input)
	if err != nil {
		return nil, err
	}
	var page foldersPageJSON
	if err := call.client.get(ctx, op, foldersPath(call.input.ProjectID), query, &page, maxResponseBytes); err != nil {
		return nil, folderError(err)
	}
	limit, _ := strconv.Atoi(query.Get("take"))
	if page.Count == nil || len(page.Data) > limit {
		return nil, invalidResponse(op, "n8n returned an unusable folder page")
	}
	return call.foldersPage(ctx, op, page)
}

// foldersPage converts one page n8n sent and leaves out the rows outside the boundary.
func (call folderCall) foldersPage(ctx context.Context, op string, page foldersPageJSON) (*FoldersPage, error) {
	out := &FoldersPage{Folders: []Folder{}, Total: *page.Count}
	for _, f := range page.Data {
		foreign := call.input.ProjectID != personalProject && f.HomeProject != nil &&
			f.HomeProject.ID != call.input.ProjectID
		if !validTargetID(f.ID) || foreign {
			return nil, invalidResponse(op, "n8n listed a folder that does not belong to the request")
		}
		folder, inside, err := call.client.listedFolder(ctx, op, call.input.ProjectID, f)
		if err != nil {
			return nil, err
		}
		if inside {
			out.Folders = append(out.Folders, folder)
		}
	}
	out.Count = len(out.Folders)
	if next := call.input.Skip + len(page.Data); len(page.Data) > 0 && next < out.Total {
		out.HasMore, out.NextSkip = true, next
	}
	return out, nil
}

func invokeFoldersGet(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "read folder"
	call, err := openFolders(ctx, op, resolved, secrets, red, raw, func(_ scope, input folderArguments) error {
		return validFolderID("folder_id", input.FolderID)
	})
	if err != nil {
		return nil, err
	}
	if err := call.client.requireFolders(ctx, op, call.input.ProjectID,
		folderArgument{"folder_id", call.input.FolderID}); err != nil {
		return nil, err
	}
	var folder folderJSON
	if err := call.client.get(ctx, op, foldersPath(call.input.ProjectID, call.input.FolderID), nil, &folder,
		maxResponseBytes); err != nil {
		return nil, folderError(err)
	}
	if folder.ID != call.input.FolderID {
		return nil, invalidResponse(op, "n8n answered with a folder other than the one requested")
	}
	out := summarizeFolderCore(folder)
	out.TotalWorkflows, out.TotalSubFolders = folder.TotalWorkflows, folder.TotalSubFolders
	return out, nil
}

// changedFolder sends one change and accepts its answer only for the folder and parent that were asked for.
func (c *Client) changedFolder(ctx context.Context, op, method, path string, body map[string]any,
	folderID string) (any, error) {
	var folder folderJSON
	if err := c.change(ctx, op, method, path, nil, body, &folder, maxResponseBytes); err != nil {
		return nil, folderError(err)
	}
	want, asked := body["parentFolderId"].(string)
	if want == rootFolderID {
		want = ""
	}
	got, reported := folder.parent()
	if !validTargetID(folder.ID) || folderID != "" && folder.ID != folderID || asked && reported && got != want {
		return nil, &provider.Error{Class: provider.ClassInvalidResponse, Op: op,
			Message: "n8n did not report the expected folder" + uncertain}
	}
	return summarizeFolderCore(folder), nil
}

func invokeFoldersCreate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "create folder"
	call, err := openFolders(ctx, op, resolved, secrets, red, raw, func(bound scope, input folderArguments) error {
		if input.Name == nil {
			return invalidRequest("name is required")
		}
		if _, err := selectFolderTarget(bound, input.ParentFolderID, true); err != nil {
			return err
		}
		return validFolderName(*input.Name)
	})
	if err != nil {
		return nil, err
	}
	parent, set, _ := folderRef("parent_folder_id", call.input.ParentFolderID)
	if err := call.client.requireFolders(ctx, op, call.input.ProjectID,
		folderArgument{"parent_folder_id", parent}); err != nil {
		return nil, err
	}
	body := map[string]any{"name": *call.input.Name}
	if set && parent != rootFolderID {
		body["parentFolderId"] = parent
	}
	return call.client.changedFolder(ctx, op, http.MethodPost, foldersPath(call.input.ProjectID), body, "")
}

func checkFolderUpdate(bound scope, input folderArguments) error {
	if err := validFolderID("folder_id", input.FolderID); err != nil {
		return err
	}
	parent, set, err := folderRef("parent_folder_id", input.ParentFolderID)
	switch {
	case err != nil:
		return err
	case input.Name == nil && !set:
		return invalidRequest("name, parent_folder_id, or both are required")
	case parent == input.FolderID:
		return invalidRequest("a folder cannot be its own parent")
	case input.Name != nil:
		if err := validFolderName(*input.Name); err != nil {
			return err
		}
	}
	_, err = selectFolderTarget(bound, input.ParentFolderID, false)
	return err
}

func invokeFoldersUpdate(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "update folder"
	call, err := openFolders(ctx, op, resolved, secrets, red, raw, checkFolderUpdate)
	if err != nil {
		return nil, err
	}
	parent, set, _ := folderRef("parent_folder_id", call.input.ParentFolderID)
	if err := call.client.requireFolders(ctx, op, call.input.ProjectID, folderArgument{"folder_id", call.input.FolderID},
		folderArgument{"parent_folder_id", parent}); err != nil {
		return nil, err
	}
	body := map[string]any{}
	if call.input.Name != nil {
		body["name"] = *call.input.Name
	}
	if set {
		body["parentFolderId"] = parent
	}
	return call.client.changedFolder(ctx, op, http.MethodPatch,
		foldersPath(call.input.ProjectID, call.input.FolderID), body, call.input.FolderID)
}

func checkFolderDelete(bound scope, input folderArguments) error {
	if err := validFolderID("folder_id", input.FolderID); err != nil {
		return err
	}
	target, _, err := folderRef("transfer_to_folder_id", input.TransferToFolder)
	if err != nil {
		return err
	}
	if target == input.FolderID {
		return invalidRequest("transfer_to_folder_id must differ from folder_id")
	}
	// Without a transfer n8n moves the workflows to the top level.
	return bound.refuseTopLevel("transfer_to_folder_id", target)
}

func invokeFoldersDelete(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "delete folder"
	call, err := openFolders(ctx, op, resolved, secrets, red, raw, checkFolderDelete)
	if err != nil {
		return nil, err
	}
	input := call.input
	target, set, _ := folderRef("transfer_to_folder_id", input.TransferToFolder)
	if err := call.client.requireFolders(ctx, op, input.ProjectID, folderArgument{"folder_id", input.FolderID},
		folderArgument{"transfer_to_folder_id", target}); err != nil {
		return nil, err
	}
	if err := call.client.refuseExcludedBelow(ctx, op, input.ProjectID, input.FolderID); err != nil {
		return nil, folderError(err)
	}
	var query url.Values
	if set {
		query = url.Values{"transferToFolderId": {target}}
	}
	if err := call.client.change(ctx, op, http.MethodDelete, foldersPath(input.ProjectID, input.FolderID), query,
		nil, nil, maxResponseBytes); err != nil {
		return nil, folderError(err)
	}
	return &FolderDeleted{ID: input.FolderID, Deleted: true}, nil
}

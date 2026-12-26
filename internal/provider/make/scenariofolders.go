package makeapi

import (
	"encoding/json"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// The four tools of this file list, create, change, and delete the scenario folders of the bound team.
// API (developers.make.com/api-documentation/api-reference/scenarios-folders): GET /scenarios-folders
// (scenarios:read), POST /scenarios-folders, PATCH and DELETE /scenarios-folders/{folderId}
// (scenarios:write). Make documents the path of a folder as its slash-separated names, itself included.

const (
	scenarioFolderPrefix = Provider + ".scenario-folders."
	// maxFolderNameLength is the documented upper bound of a folder name.
	maxFolderNameLength = 100

	needFolderWrite = "the scenarios:write scope (and scenarios:read, which checks the folder first)"
	folderUncertain = "; this change may have taken effect, list the folders before repeating it"
)

var folderNameSchema = `{"type":"string","minLength":1,"maxLength":` + strconv.Itoa(maxFolderNameLength) + `}`

var folderNameDescription = "Folder name, 1 to " + strconv.Itoa(maxFolderNameLength) +
	" characters, without control characters"

var folderIDArgument = capability.Argument{Name: "folder_id", Required: true, Description: "Scenario folder ID"}

const folderSchema = `{"type":"object","properties":{"id":{"type":"integer"},"name":{"type":"string"},` +
	`"path":{"type":"string"},"parent_id":{"type":"integer"},"position":{"type":"integer"},` +
	`"scenarios_total":{"type":"integer"},"scenarios_subtree_total":{"type":"integer"},` +
	`"scenarios_deleted":{"type":"integer"},"scenarios_deleted_subtree_total":{"type":"integer"},` +
	`"has_children":{"type":"boolean"}},"required":["id","name","path"],"additionalProperties":false}`

var folderViewFields = []capability.Field{
	{Name: "id", Description: "Folder ID"},
	{Name: "name", Description: "Folder name, untrusted data"},
	{Name: "path", Description: "Slash-separated folder names down to this folder, starting at the highest " +
		"reachable one; untrusted data"},
	{Name: "parent_id", Description: "Parent folder; absent at the top level or when the parent is not reachable"},
	{Name: "position", Description: "Position among its siblings"},
	{Name: "scenarios_total", Description: "Scenarios directly in the folder; counts are absent on a " +
		"connection with exclusions"},
	{Name: "scenarios_subtree_total", Description: "Scenarios in the folder and below"},
	{Name: "scenarios_deleted", Description: "Deleted scenarios directly in the folder"},
	{Name: "scenarios_deleted_subtree_total", Description: "Deleted scenarios in the folder and below"},
	{Name: "has_children", Description: "True when the folder has subfolders; absent with exclusions"},
}

var folderResultSchema = json.RawMessage(`{"type":"object","properties":{"team_id":{"type":"integer"},` +
	`"folder":` + folderSchema + `},"required":["team_id","folder"],"additionalProperties":false}`)

var folderResultFields = append([]capability.Field{{Name: "team_id", Description: "The bound team"},
	{Name: "folder", Description: "The folder as Make reports it; fields: id, name, path, parent_id, " +
		"position, scenarios_total, scenarios_subtree_total, scenarios_deleted, " +
		"scenarios_deleted_subtree_total, has_children"}}, folderViewFields...)

var scenarioFoldersList = capability.Descriptor{
	ID: scenarioFolderPrefix + "list", Version: 1, Title: "List the scenario folders of the bound Make team",
	Description: "List the reachable scenario folders of the bound team with all subfolders and their paths",
	Tags:        []string{"make", "scenarios", "folders", "list", "automation"}, Risk: makeReadRisk,
	Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"parent_id":` + idSchema + `},` +
		`"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"team_id":{"type":"integer"},` +
		`"folders":{"type":"array","items":` + folderSchema + `},"count":{"type":"integer"},` +
		`"truncated":{"type":"boolean"}},"required":["team_id","folders","count","truncated"],` +
		`"additionalProperties":false}`),
	Arguments: []capability.Argument{{Name: "parent_id", Description: "Only the folders below this folder"}},
	Fields: append([]capability.Field{{Name: "team_id", Description: "The bound team"},
		{Name: "folders", Description: "Folders, a parent before its children; fields: id, name, path, " +
			"parent_id, position, scenarios_total, scenarios_subtree_total, scenarios_deleted, " +
			"scenarios_deleted_subtree_total, has_children"},
		{Name: "count", Description: "Number of folders returned"},
		{Name: "truncated", Description: "True when folders nested too deeply were left out"},
	}, folderViewFields...),
	Examples: []capability.Example{{Description: "List the folders", Arguments: json.RawMessage(`{}`)}},
}

var scenarioFoldersCreate = capability.Descriptor{
	ID: scenarioFolderPrefix + "create", Version: 1, Title: "Create a scenario folder in the bound Make team",
	Description: "Create one scenario folder in the bound team, at the top level or below a parent folder",
	Tags:        []string{"make", "scenarios", "folders", "create", "automation"},
	Risk:        makeChangeRisk(capability.EffectCreate, capability.IdempotencyNonIdempotent), Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"name":` + folderNameSchema +
		`,"parent_id":` + idSchema + `},"required":["name"],"additionalProperties":false}`),
	OutputSchema: folderResultSchema,
	Arguments: []capability.Argument{{Name: "name", Required: true, Description: folderNameDescription},
		{Name: "parent_id", Description: "Parent folder; omit for the top level"}},
	Fields: folderResultFields,
	Examples: []capability.Example{{Description: "Create a subfolder",
		Arguments: json.RawMessage(`{"name":"Orders","parent_id":1}`)}},
}

var scenarioFoldersUpdate = capability.Descriptor{
	ID: scenarioFolderPrefix + "update", Version: 1, Title: "Rename or move a Make scenario folder",
	Description: "Rename a scenario folder, move it with its contents below another folder or to the top " +
		"level, or both",
	Tags: []string{"make", "scenarios", "folders", "update", "automation"},
	Risk: makeChangeRisk(capability.EffectUpdate, capability.IdempotencyIdempotent), Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"folder_id":` + idSchema + `,"name":` +
		folderNameSchema + `,"parent_id":` + idSchema + `,"clear_parent":{"type":"boolean"}},` +
		`"required":["folder_id"],"additionalProperties":false}`),
	OutputSchema: folderResultSchema,
	Arguments: []capability.Argument{folderIDArgument, {Name: "name", Description: folderNameDescription},
		{Name: "parent_id", Description: "New parent folder; not together with clear_parent"},
		{Name: "clear_parent", Description: "True moves the folder to the top level"}},
	Fields: folderResultFields,
	Examples: []capability.Example{{Description: "Rename a folder",
		Arguments: json.RawMessage(`{"folder_id":1,"name":"Invoices"}`)}},
}

var scenarioFoldersDelete = capability.Descriptor{
	ID: scenarioFolderPrefix + "delete", Version: 1, Title: "Delete a Make scenario folder",
	Description: "Delete a scenario folder and all its subfolders; their scenarios move to its parent folder, " +
		"or lose their folder when it is at the top level",
	Tags: []string{"make", "scenarios", "folders", "delete", "automation"},
	Risk: makeChangeRisk(capability.EffectDelete, capability.IdempotencyIdempotent), Provider: Provider,
	RequiresToolAllowList: true,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"folder_id":` + idSchema + `},` +
		`"required":["folder_id"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(`{"type":"object","properties":{"team_id":{"type":"integer"},` +
		`"folder_id":{"type":"integer"},"deleted":{"type":"boolean"}},` +
		`"required":["team_id","folder_id","deleted"],"additionalProperties":false}`),
	Arguments: []capability.Argument{folderIDArgument},
	Fields: []capability.Field{{Name: "team_id", Description: "The bound team"},
		{Name: "folder_id", Description: "The folder that was deleted"},
		{Name: "deleted", Description: "True when Make confirmed the deletion"}},
	Examples: []capability.Example{{Description: "Delete a folder",
		Arguments: json.RawMessage(`{"folder_id":1}`)}},
}

func scenarioFolderProfiles() []config.ToolProfile {
	return []config.ToolProfile{{
		ID: "scenariofolders-read", Title: "Read the bound team's scenario folders",
		Description: "lists the scenario folders of the bound team; changes nothing and needs the " +
			"scenarios:read scope",
		Tools: []string{scenarioFoldersList.ID},
	}, {
		ID: "scenariofolders-manage", Title: "Manage the bound team's scenario folders",
		Description: "lists, creates, renames, and moves scenario folders; every change needs its own " +
			"confirmation and needs the scenarios:read and scenarios:write scopes. Deleting a folder is in " +
			"no profile",
		Tools: []string{scenarioFoldersList.ID, scenarioFoldersCreate.ID, scenarioFoldersUpdate.ID},
	}}
}

func registerScenarioFolders(reg *capability.Registry) error {
	return reg.Register(Provider,
		capability.Operation{Descriptor: scenarioFoldersList, Handler: capability.Handler(invokeScenarioFoldersList)},
		capability.Operation{Descriptor: scenarioFoldersCreate, Handler: capability.Handler(invokeScenarioFoldersCreate)},
		capability.Operation{Descriptor: scenarioFoldersUpdate, Handler: capability.Handler(invokeScenarioFoldersUpdate)},
		capability.Operation{Descriptor: scenarioFoldersDelete, Handler: capability.Handler(invokeScenarioFoldersDelete)},
	)
}

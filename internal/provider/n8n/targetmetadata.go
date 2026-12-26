package n8n

import "github.com/castrowithcee/qatlas-connect/internal/config"

// targetMetadata describes the targets and exclusions of a connection to people and to the configuration.
var targetMetadata = config.TargetMetadata{
	Label:    "projects, folders, and workflows",
	Multiple: true,
	Description: "optional allow-lists of this instance: project/PROJECT_ID (Enterprise Projects feature), " +
		"folder/FOLDER_ID, and workflow/WORKFLOW_ID; without any, every workflow and execution this API key can " +
		"reach is reachable. Folder and workflow targets together form one list: a workflow is reachable when it " +
		"is named or lies in a listed folder or below it. Project targets narrow that list further. Projects and " +
		"folders are checked against the instance's own report, never against local configuration alone; an " +
		"instance or Public API version that does not report them fails the check closed instead of guessing. An " +
		"optional exclude list of the same three forms takes a project, a folder with everything below it, or a " +
		"workflow out of what the connection reaches, and wins over every target; it removes objects but never " +
		"tools. Instance-wide tools filter or refuse single calls, and totals they report may still count " +
		"excluded objects",
	Kinds: []config.TargetKind{{
		Name: "project",
		Description: "one project (Enterprise Projects feature) of the bound instance; optional, and " +
			"may be listed more than once; find its ID in the n8n editor's project settings URL or in " +
			"a workflow's own project membership",
		Forms:        []string{"project/PROJECT_ID"},
		ExcludeForms: []string{"project/PROJECT_ID"},
	}, {
		Name:         "workflow",
		Description:  "one workflow of the bound instance; optional, and may be listed more than once",
		Forms:        []string{"workflow/WORKFLOW_ID"},
		Parents:      []string{"project"},
		ExcludeForms: []string{"workflow/WORKFLOW_ID"},
	}, {
		Name: "folder",
		Description: "one folder of the bound instance with everything below it; optional, and may be listed more " +
			"than once. New workflows and folders must be placed inside it; the API key needs the scope to list " +
			"folders",
		Forms:   []string{"folder/FOLDER_ID"},
		Parents: []string{"project"},
		Nested:  true,
		// Without the Projects feature the folders of the personal project are listed at the top.
		Top:          true,
		ExcludeForms: []string{"folder/FOLDER_ID"},
	}},
	Reaches:     reaches,
	Validate:    validateTarget,
	ValidateSet: func(values []string) error { _, err := parseScope(values); return err },
}

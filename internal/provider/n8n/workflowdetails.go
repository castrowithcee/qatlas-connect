package n8n

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// What only workflows.create accepts beyond the arguments it shares with workflows.update.

var workflowDetailProperties = `"description":{"type":"string","maxLength":` + strconv.Itoa(maxLongTextLength) + `},` +
	`"parent_folder_id":{"anyOf":[` + targetIDSchema + `,{"type":"null"}]},` +
	`"static_data":{"anyOf":[{"type":"string"},{"type":"object"}]},` +
	`"pin_data":{"anyOf":[{"type":"object"},{"type":"null"}]}`

var workflowDetailArguments = []capability.Argument{
	{Name: "description", Description: "Description of the workflow, at most " + strconv.Itoa(maxLongTextLength) +
		" characters"},
	{Name: "parent_folder_id", Description: "Folder to place the workflow in; n8n refuses a folder that is not " +
		"in the target project (project_id, else the personal project of the API key owner). Omitted or null " +
		"places it at the project root"},
	{Name: "static_data", Description: "Data the workflow keeps between executions, an object or a string holding " +
		"JSON. May hold confidential data; put no secret into it"},
	{Name: "pin_data", Description: "Pinned sample data keyed by node name, or null. May hold confidential data; " +
		"put no secret into it"},
}

type workflowDetails struct {
	Description    *string         `json:"description"`
	ParentFolderID json.RawMessage `json:"parent_folder_id"`
	StaticData     json.RawMessage `json:"static_data"`
	PinData        json.RawMessage `json:"pin_data"`
}

// addTo adds what the caller set to a create body and holds the whole body to the size limit again. No
// error quotes a value.
func (d workflowDetails) addTo(body map[string]any) error {
	if len(d.StaticData) > 0 && d.StaticData[0] == '"' {
		var text string
		if json.Unmarshal(d.StaticData, &text) != nil || !json.Valid([]byte(text)) {
			return invalidRequest("static_data must be an object or a string holding JSON")
		}
	}
	if d.Description != nil {
		body["description"] = *d.Description
	}
	for key, value := range map[string]json.RawMessage{
		"parentFolderId": d.ParentFolderID, "staticData": d.StaticData, "pinData": d.PinData} {
		if len(value) > 0 {
			body[key] = value
		}
	}
	encoded, err := json.Marshal(body)
	if err != nil || len(encoded) > maxWorkflowWriteBytes {
		return invalidRequest(fmt.Sprintf("the workflow definition is larger than the %d byte limit",
			maxWorkflowWriteBytes))
	}
	return nil
}

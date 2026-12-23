package n8n

import (
	"encoding/json"
	"reflect"
)

// The read view of a workflow's settings.

// workflowSettingsJSON mirrors the settings of n8n's workflowPublicDto. The two save flags are a boolean or
// "DEFAULT", so they are read raw.
type workflowSettingsJSON struct {
	SaveExecutionProgress    json.RawMessage    `json:"saveExecutionProgress"`
	SaveManualExecutions     json.RawMessage    `json:"saveManualExecutions"`
	SaveDataErrorExecution   string             `json:"saveDataErrorExecution"`
	SaveDataSuccessExecution string             `json:"saveDataSuccessExecution"`
	ExecutionTimeout         json.Number        `json:"executionTimeout"`
	ErrorWorkflow            string             `json:"errorWorkflow"`
	Timezone                 string             `json:"timezone"`
	ExecutionOrder           string             `json:"executionOrder"`
	BinaryMode               string             `json:"binaryMode"`
	CallerPolicy             string             `json:"callerPolicy"`
	CallerIDs                string             `json:"callerIds"`
	TimeSavedMode            string             `json:"timeSavedMode"`
	TimeSavedPerExecution    json.Number        `json:"timeSavedPerExecution"`
	RedactionPolicy          string             `json:"redactionPolicy"`
	RedactCallerExecutions   *bool              `json:"redactCallerExecutions"`
	AvailableInMCP           *bool              `json:"availableInMCP"`
	CustomTelemetryTags      []telemetryTagJSON `json:"customTelemetryTags"`
	CredentialResolverID     string             `json:"credentialResolverId"`
}

// WorkflowSettings is the typed settings object of a workflow. Texts are untrusted data.
type WorkflowSettings struct {
	SaveExecutionProgress    any                   `json:"save_execution_progress,omitempty"`
	SaveManualExecutions     any                   `json:"save_manual_executions,omitempty"`
	SaveDataErrorExecution   string                `json:"save_data_error_execution,omitempty"`
	SaveDataSuccessExecution string                `json:"save_data_success_execution,omitempty"`
	ExecutionTimeout         json.Number           `json:"execution_timeout,omitempty"`
	ErrorWorkflow            string                `json:"error_workflow,omitempty"`
	Timezone                 string                `json:"timezone,omitempty"`
	ExecutionOrder           string                `json:"execution_order,omitempty"`
	BinaryMode               string                `json:"binary_mode,omitempty"`
	CallerPolicy             string                `json:"caller_policy,omitempty"`
	CallerIDs                string                `json:"caller_ids,omitempty"`
	TimeSavedMode            string                `json:"time_saved_mode,omitempty"`
	TimeSavedPerExecution    json.Number           `json:"time_saved_per_execution,omitempty"`
	RedactionPolicy          string                `json:"redaction_policy,omitempty"`
	RedactCallerExecutions   *bool                 `json:"redact_caller_executions,omitempty"`
	AvailableInMCP           *bool                 `json:"available_in_mcp,omitempty"`
	CustomTelemetryTags      []ProjectTelemetryTag `json:"custom_telemetry_tags,omitempty"`
	CredentialResolverID     string                `json:"credential_resolver_id,omitempty"`
}

// saveFlagOf keeps a boolean or text setting and drops any other JSON type.
func saveFlagOf(raw json.RawMessage) any {
	var value any
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil {
		return nil
	}
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		if text := cappedText(typed); text != "" {
			return text
		}
	}
	return nil
}

func settingsOf(s *workflowSettingsJSON) *WorkflowSettings {
	if s == nil {
		return nil
	}
	out := WorkflowSettings{SaveExecutionProgress: saveFlagOf(s.SaveExecutionProgress),
		SaveManualExecutions:     saveFlagOf(s.SaveManualExecutions),
		SaveDataErrorExecution:   cappedText(s.SaveDataErrorExecution),
		SaveDataSuccessExecution: cappedText(s.SaveDataSuccessExecution), ExecutionTimeout: s.ExecutionTimeout,
		ErrorWorkflow: cappedText(s.ErrorWorkflow), Timezone: cappedText(s.Timezone),
		ExecutionOrder: cappedText(s.ExecutionOrder), BinaryMode: cappedText(s.BinaryMode),
		CallerPolicy: cappedText(s.CallerPolicy), CallerIDs: cappedLongText(s.CallerIDs),
		TimeSavedMode: cappedText(s.TimeSavedMode), TimeSavedPerExecution: s.TimeSavedPerExecution,
		RedactionPolicy:        cappedText(s.RedactionPolicy),
		RedactCallerExecutions: s.RedactCallerExecutions, AvailableInMCP: s.AvailableInMCP,
		CustomTelemetryTags:  telemetryTagsOf(s.CustomTelemetryTags),
		CredentialResolverID: cappedText(s.CredentialResolverID)}
	if reflect.ValueOf(out).IsZero() {
		return nil
	}
	return &out
}

var saveFlagSchema = `{"anyOf":[{"type":"boolean"},{"type":"string"}]}`

var workflowSettingsSchema = `{"type":"object","properties":{` +
	`"save_execution_progress":` + saveFlagSchema + `,"save_manual_executions":` + saveFlagSchema + `,` +
	`"save_data_error_execution":{"type":"string"},"save_data_success_execution":{"type":"string"},` +
	`"execution_timeout":{"type":"number"},"error_workflow":{"type":"string"},"timezone":{"type":"string"},` +
	`"execution_order":{"type":"string"},"binary_mode":{"type":"string"},"caller_policy":{"type":"string"},` +
	`"caller_ids":{"type":"string"},"time_saved_mode":{"type":"string"},` +
	`"time_saved_per_execution":{"type":"number"},"redaction_policy":{"type":"string"},` +
	`"redact_caller_executions":{"type":"boolean"},"available_in_mcp":{"type":"boolean"},"custom_telemetry_tags":` + telemetryTagsSchema + `,` +
	`"credential_resolver_id":{"type":"string"}},"additionalProperties":false}`

package n8n

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const (
	detailsCreate = `{"name":"W","nodes":[{"id":"1","name":"N","type":"t"%s}],"connections":{},"settings":{%s}%s}`
	detailsNode   = `{"disabled":false,%s"id":"1","name":"N","type":"t"}`
	detailsCanary = "detail-canary-value"
)

func createServer(t *testing.T) (*environment, *[]call) {
	calls := &[]call{}
	return newEnvironment(t, calls, func(*http.Request) (*http.Response, error) {
		return jsonResponse(200, `{"id":"9","name":"W","nodes":[],"connections":{}}`), nil
	}), calls
}

func TestWorkflowCreateSendsTheOptionalDetails(t *testing.T) {
	want := func(node, settings, before, after string) string {
		return `{"connections":{},` + before + `"name":"W","nodes":[` + fmt.Sprintf(detailsNode, node) + `],` +
			after + `"settings":{` + settings + `}}`
	}
	after := func(member string) string {
		return strings.TrimSuffix(want("", "", "", ""), "}") + "," + member + "}"
	}
	tests := []struct{ node, settings, top, body string }{
		{body: want("", "", "", "")},
		{top: `,"description":"d"`, body: want("", "", `"description":"d",`, "")},
		{top: `,"parent_folder_id":"F_1"`, body: want("", "", "", `"parentFolderId":"F_1",`)},
		{top: `,"parent_folder_id":null`, body: want("", "", "", `"parentFolderId":null,`)},
		{top: `,"static_data":{"lastId":12345678901234567890}`,
			body: after(`"staticData":{"lastId":12345678901234567890}`)},
		{top: `,"static_data":"{\"lastId\":1}"`, body: after(`"staticData":"{\"lastId\":1}"`)},
		{top: `,"pin_data":{"N":[{"json":{"a":1}}]}`, body: want("", "", "", `"pinData":{"N":[{"json":{"a":1}}]},`)},
		{settings: `"redact_caller_executions":false`, body: want("", `"redactCallerExecutions":false`, "", "")},
		{node: `,"extends_credential":"httpBasicAuth"`,
			body: want(`"extendsCredential":"httpBasicAuth",`, "", "", "")},
	}
	for _, tt := range tests {
		env, calls := createServer(t)
		arguments := fmt.Sprintf(detailsCreate, tt.node, tt.settings, tt.top)
		if _, err := env.confirmed(workflowsCreate.ID, "open", arguments); err != nil || len(*calls) != 2 ||
			(*calls)[0].body != tt.body {
			t.Errorf("%s: %v, calls %+v, want %s", arguments, err, *calls, tt.body)
		}
	}
}

func TestWorkflowCreateRefusesInvalidDetailsBeforeAnySecretOrRequest(t *testing.T) {
	large := strings.Repeat("x", maxWorkflowWriteBytes)
	for _, tt := range []struct{ node, settings, top string }{
		{top: `,"description":"` + strings.Repeat("d", maxLongTextLength+1) + `"`},
		{top: `,"parent_folder_id":"a/b"`},
		{top: `,"static_data":"` + detailsCanary + `"`},
		{top: `,"static_data":[1]`},
		{top: `,"static_data":{"a":"` + detailsCanary + large + `"}`},
		{top: `,"pin_data":"` + detailsCanary + `"`},
		{top: `,"pin_data":{"N":"` + detailsCanary + large + `"}`},
		{settings: `"redact_caller_executions":"no"`},
		{node: `,"extends_credential":""`},
	} {
		env, calls := createServer(t)
		_, err := env.confirmed(workflowsCreate.ID, "open", fmt.Sprintf(detailsCreate, tt.node, tt.settings, tt.top))
		if !isInvalidRequest(err) || strings.Contains(err.Error(), detailsCanary) || len(*calls) != 0 || *env.reads != 0 {
			t.Errorf("%.60s%.60s%.60s: %.200v, calls %d, reads %d", tt.node, tt.settings, tt.top, err, len(*calls), *env.reads)
		}
	}
}

// The details are offered by create alone; update keeps its contract.
func TestWorkflowUpdateDoesNotTakeTheCreateDetails(t *testing.T) {
	for _, tt := range []struct{ node, settings, top string }{
		{top: `,"description":"d"`}, {top: `,"parent_folder_id":"F1"`}, {top: `,"static_data":{}`},
		{top: `,"pin_data":{}`}, {settings: `"redact_caller_executions":false`}, {node: `,"extends_credential":"c"`},
	} {
		env, calls := createServer(t)
		arguments := `{"workflow_id":"9",` + fmt.Sprintf(detailsCreate, tt.node, tt.settings, tt.top)[1:]
		if _, err := env.confirmed(workflowsUpdate.ID, "open", arguments); !isInvalidRequest(err) || len(*calls) != 0 {
			t.Errorf("%s: %v, calls %d", arguments, err, len(*calls))
		}
	}
}

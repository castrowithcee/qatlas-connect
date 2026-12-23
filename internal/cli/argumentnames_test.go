package cli

import (
	"encoding/json"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"
)

// A wrong argument or field name is refused in the same words on the command line and over MCP, and the
// words hold the right call; no credential is read for it.
func TestWrongNamesNameTheRightOnesOverCLIAndMCP(t *testing.T) {
	path := githubConfig(t)
	var reads atomic.Int32
	const issue = "; valid arguments: number (required), repository:OWNER/REPO"
	const owner = "give exactly one of repository as OWNER/REPO or organization as orgs/LOGIN, never both or neither"
	const fieldsOwner = "give exactly one of repository as OWNER/REPO, organization as orgs/LOGIN, or owner as " +
		"users/LOGIN or orgs/LOGIN"
	for _, tt := range []struct{ operation, arguments, fields, want string }{
		{"github.issue-fields.list", `{}`, "", fieldsOwner},
		{"github.action-variables.list", `{}`, "", owner},
		{"github.issues.get", `{"issue_number":42}`, "",
			`unknown argument "issue_number" (did you mean "number"?)` + issue},
		{"github.issue-dependencies.list", `{"number":42}`, "number",
			`unknown field "number"; fields selects only top-level members of this result: blocked_by, blocking, ` +
				`has_more, next_cursor, repository, withheld`},
		{"github.issues.get", `{"number":42,"target":"a"}`, "", `unknown argument "target"` + issue},
		{"github.issues.get", `{"owner":"a","repo":"b","number":42}`, "",
			`unknown arguments "owner", "repo" (did you mean "repository"?)` + issue},
		{"github.pull-requests.merge", `{"number":42,"merge_method":"squash"}`, "",
			`unknown argument "merge_method" (did you mean "method"?); valid arguments: number (required), ` +
				`sha (required), method:merge|squash|rebase, commit_title, commit_message, repository:OWNER/REPO`},
		{"github.issues.close", `{"number":42,"reason":"completed"}`, "",
			`unknown argument "reason" (did you mean "state_reason"?); valid arguments: number (required), ` +
				`state_reason:completed|not_planned|duplicate, repository:OWNER/REPO`},
	} {
		args := []string{"invoke", tt.operation, "--connection", "code", "--config", path, "--confirm"}
		call := map[string]any{"operation": tt.operation, "connection": "code", "confirm": true,
			"arguments": json.RawMessage(tt.arguments)}
		if tt.fields != "" {
			args = append(args, "--fields", tt.fields)
			call["fields"] = []string{tt.fields}
		}
		code, stdout, stderr := runTwentyCLI(t, &reads, tt.arguments, args...)
		if code != exitUsage || stdout != "" {
			t.Errorf("%s %s: exit=%d stdout=%q", tt.operation, tt.arguments, code, stdout)
		}
		params, _ := json.Marshal(call)
		responses, _ := runMCPWithOptions(t, sharedRegistry(), `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{`+mcpTestMeta+
			`,"name":"invoke","arguments":`+string(params)+`}}`+"\n", &Options{Config: path, Redactor: &redact.Redactor{}})
		result := toolResultFrom(t, responses["1"])
		want := "invalid-request: " + tt.want
		if got := messageWithStep(stderr); got != want || !result.IsError || result.Content[0].Text != want {
			t.Errorf("%s %s:\nCLI  %q\nMCP  %q\nwant %q", tt.operation, tt.arguments, got, result.Content[0].Text, want)
		}
	}
	if reads.Load() != 0 {
		t.Error("a refused call read a credential")
	}
}

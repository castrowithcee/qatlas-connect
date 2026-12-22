package googlecloud

import (
	"net/http"
	"strings"
	"testing"
)

const testUniqueID = "103456789012345678901"

// accountChangeTools are the tools that change an existing service account or one of its keys, with the
// arguments besides project_id and account, and the path suffix of their request.
var accountChangeTools = []struct{ id, extra, suffix string }{
	{serviceAccountsPatchID, `,"description":"x"`, ""},
	{serviceAccountsDisableID, "", ":disable"},
	{serviceAccountsEnableID, "", ":enable"},
	{serviceAccountsDeleteID, "", ""},
	{serviceAccountKeysDisableID, `,"key_id":"k1"`, "/keys/k1:disable"},
	{serviceAccountKeysEnableID, `,"key_id":"k1"`, "/keys/k1:enable"},
	{serviceAccountKeysDeleteID, `,"key_id":"k1"`, "/keys/k1"},
}

func proofEnvironment(t *testing.T, tool string) *environment {
	t.Helper()
	return revokeEnvironment(t, []string{"projects/example-project-123"}, []string{tool})
}

func accountArgs(account, extra string) string {
	return `{"project_id":"example-project-123","account":"` + account + `"` + extra + `}`
}

func TestAccountChangesWithoutAProvenProjectSendNoChange(t *testing.T) {
	accounts := []string{testUniqueID, "415104041262-compute" + "@" + "developer.gserviceaccount.com",
		"example-other-9" + "@" + "appspot.gserviceaccount.com"}
	replies := map[string]reply{
		"other project": okReply(`{"name":"projects/example-other-9/serviceAccounts/x","projectId":"example-other-9",` +
			`"uniqueId":"` + testUniqueID + `"}`),
		"no project": okReply(`{"name":"projects/example-project-123/serviceAccounts/x","uniqueId":"` +
			testUniqueID + `"}`),
		"failed read": {status: 403, body: errorObject(403, "PERMISSION_DENIED", "")},
	}
	for _, tool := range accountChangeTools {
		for _, account := range accounts {
			for name, answer := range replies {
				e := proofEnvironment(t, tool.id)
				e.fake.routes[acctPath+account] = answer
				_, err := e.invokeConfirmed(tool.id, accountArgs(account, tool.extra))
				if err == nil {
					t.Errorf("%s %s %s: accepted", tool.id, account, name)
					continue
				}
				if api := e.fake.api(); len(api) != 1 || api[0].method != "GET" {
					t.Errorf("%s %s %s: requests = %+v", tool.id, account, name, api)
				}
				for _, named := range []string{"example-other-9", account, "projects/example-project-123"} {
					if strings.Contains(err.Error(), named) {
						t.Errorf("%s %s: refusal names %q: %v", tool.id, name, named, err)
					}
				}
			}
		}
	}
}

func TestAccountChangesByUniqueIDReadOnceThenChange(t *testing.T) {
	for _, tool := range accountChangeTools {
		e := proofEnvironment(t, tool.id)
		row := `{"name":"projects/example-project-123/serviceAccounts/` + acctEmail +
			`","projectId":"example-project-123","uniqueId":"` + testUniqueID + `"}`
		e.fake.hook = func(n int, _ *http.Request) *reply {
			answer := okReply(row)
			return &answer
		}
		if _, err := e.invokeConfirmed(tool.id, accountArgs(testUniqueID, tool.extra)); err != nil {
			t.Errorf("%s: %v", tool.id, err)
			continue
		}
		api := e.fake.api()
		if len(api) != 2 || api[0].method != "GET" || !strings.HasSuffix(api[0].url, acctPath+testUniqueID) ||
			api[1].method == "GET" || !strings.HasSuffix(api[1].url, acctPath+testUniqueID+tool.suffix) {
			t.Errorf("%s: requests = %+v", tool.id, api)
		}
	}
}

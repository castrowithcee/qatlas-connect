package n8n

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestMemberRightsAreNotExtendedOverExcludedObjects(t *testing.T) {
	const shares = `{"id":"W_X","nodes":[],"connections":{},"shared":[{"role":"workflow:owner","projectId":%q}%s]}`
	editor := func(share string) string { return `,{"role":"workflow:editor"` + share + `}` }
	unreadable := func() (*http.Response, error) { return jsonResponse(403, `{}`), nil }
	for name, tt := range map[string]struct {
		excludes []string
		workflow string
		list     func() (*http.Response, error)
		refused  bool
		reads    int
	}{
		"owned workflow": {[]string{"workflow/W_X"}, fmt.Sprintf(shares, ownProject, ""), nil, true, 1},
		"workflow shared in": {[]string{"workflow/W_X"},
			fmt.Sprintf(shares, foreignProject, editor(`,"projectId":"`+ownProject+`"`)), nil, true, 1},
		"share without a project": {[]string{"workflow/W_X"}, fmt.Sprintf(shares, foreignProject, editor("")), nil, true, 1},
		"workflow without shares": {[]string{"workflow/W_X"}, `{"id":"W_X","nodes":[],"connections":{}}`, nil, true, 1},
		"workflow elsewhere":      {[]string{"workflow/W_X"}, fmt.Sprintf(shares, foreignProject, ""), nil, false, 1},
		"held folder":             {[]string{"folder/EXCL"}, "", nil, true, 1},
		"unreadable folders":      {[]string{"folder/EXCL"}, "", unreadable, true, 1},
		"folder elsewhere":        {[]string{"folder/ELSEWHERE"}, "", nil, false, 1},
		"excluded project only":   {[]string{"project/" + exclProject}, "", nil, false, 0},
	} {
		server := newScopeServer(t)
		server.list = tt.list
		handler := func(r *http.Request) (*http.Response, error) {
			switch {
			case strings.Contains(r.URL.Path, "/users"):
				return jsonResponse(204, ``), nil
			case strings.HasSuffix(r.URL.Path, "/workflows/W_X"):
				return jsonResponse(200, tt.workflow), nil
			}
			return server.handle(r)
		}
		resolved := excludingConnection([]string{"project/" + ownProject}, tt.excludes...)
		for tool, fn := range map[string]invokeFunc{"add": invokeMembersAdd, "set-role": invokeMembersSetRole} {
			_, calls, err := run(t, fn, resolved, memberArgs("project:viewer"), handler)
			changed := slices.ContainsFunc(calls, func(c call) bool { return c.method != http.MethodGet })
			reads := len(calls)
			if changed {
				reads--
			}
			if tt.refused != isInvalidRequest(err) || changed == tt.refused || reads != tt.reads ||
				err != nil && (strings.Contains(err.Error(), "W_X") || strings.Contains(err.Error(), "EXCL")) {
				t.Errorf("%s %s: err = %v, calls = %+v", name, tool, err, calls)
			}
		}
		_, calls, err := run(t, invokeMembersRemove, resolved, memberArgs("project:viewer"), handler)
		if err != nil || len(calls) != 1 || !isDelete(calls[0]) {
			t.Errorf("%s remove: err = %v, calls = %+v", name, err, calls)
		}
	}
}

func TestMemberRightsWithAnExcludedWorkflowThatCannotBeRead(t *testing.T) {
	resolved := excludingConnection([]string{"project/" + ownProject}, "workflow/W_X")
	for status, sent := range map[int]int{403: 1, 500: 1, 404: 2} {
		_, calls, err := run(t, invokeMembersAdd, resolved, memberArgs("project:viewer"),
			func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodGet {
					return jsonResponse(status, `{}`), nil
				}
				return jsonResponse(201, ``), nil
			})
		if len(calls) != sent || (err == nil) != (sent == 2) {
			t.Errorf("%d: err = %v, calls = %+v", status, err, calls)
		}
	}
}

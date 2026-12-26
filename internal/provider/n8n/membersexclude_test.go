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
		"folder elsewhere":        {[]string{"folder/ELSEWHERE"}, "", nil, false, 2},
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

// sharingInstance answers the workflow list of ownProject page by page and the folder lists of both projects.
type sharingInstance struct {
	pages   []string // the last one repeats
	status  int      // of the workflow list
	folders int      // status of the owning project's folder list
	listed  int
	bad     []string // unexpected list queries
}

func (s *sharingInstance) handle(r *http.Request) (*http.Response, error) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/workflows"):
		query := r.URL.Query()
		if query.Get("projectId") != ownProject || query.Get("includeParentFolder") != "true" ||
			query.Get("excludePinnedData") != "true" || query.Get("limit") != "25" ||
			(query.Get("cursor") != "") != (s.listed > 0) {
			s.bad = append(s.bad, query.Encode())
		}
		s.listed++
		return jsonResponse(s.status, s.pages[min(s.listed, len(s.pages))-1]), nil
	case strings.HasSuffix(r.URL.Path, ownProject+"/folders"):
		return jsonResponse(200, `{"count":0,"data":[]}`), nil
	case strings.HasSuffix(r.URL.Path, foreignProject+"/folders"):
		return jsonResponse(s.folders, `{"count":3,"data":[{"id":"EXCL","parentFolder":null},`+
			`{"id":"BELOW","parentFolder":{"id":"EXCL"}},{"id":"BESIDE","parentFolder":null}]}`), nil
	}
	return jsonResponse(204, ``), nil
}

func TestMemberRightsAreNotExtendedOverWorkflowsSharedFromExcludedFolders(t *testing.T) {
	page := func(owner, into, parent string) string {
		return workflowsPageJSONOf(fmt.Sprintf(`{"id":"W_S","nodes":[],"connections":{},"shared":[`+
			`{"role":"workflow:owner","projectId":%q},{"role":"workflow:editor","projectId":%q}]%s}`, owner, into, parent))
	}
	in := func(folder string) string { return `,"parentFolder":{"id":"` + folder + `","name":"F"}` }
	shared := func(parent string) []string { return []string{page(foreignProject, ownProject, parent)} }
	const more = `{"data":[],"nextCursor":"next"}`
	for name, tt := range map[string]struct {
		pages           []string
		status, folders int
		refused         bool
		reads           int
	}{
		"in the excluded folder":    {shared(in("EXCL")), 200, 200, true, 3},
		"below the excluded folder": {shared(in("BELOW")), 200, 200, true, 3},
		"on the second page":        {append([]string{more}, shared(in("EXCL"))...), 200, 200, true, 4},
		"folders unreadable":        {shared(in("BESIDE")), 200, 403, true, 3},
		"folder not in the tree":    {shared(in("GONE")), 200, 200, true, 3},
		"no folder reported":        {shared(""), 200, 200, true, 2},
		"workflows unreadable":      {[]string{`{}`}, 403, 200, true, 2},
		"answer without a list":     {[]string{`{}`}, 200, 200, true, 2},
		"list without an end":       {[]string{more}, 200, 200, true, 1 + maxSharedLookupPages},
		"in another folder":         {shared(in("BESIDE")), 200, 200, false, 3},
		"at the top level":          {shared(`,"parentFolder":null`), 200, 200, false, 2},
		"owned by the project":      {[]string{page(ownProject, foreignProject, "")}, 200, 200, false, 2},
		"not shared into it":        {[]string{page(foreignProject, exclProject, in("EXCL"))}, 200, 200, false, 2},
		"no workflow":               {[]string{workflowsPageJSONOf()}, 200, 200, false, 2},
	} {
		check := func(tool string, fn invokeFunc, refused bool, sent int) {
			server := &sharingInstance{pages: tt.pages, status: tt.status, folders: tt.folders}
			_, calls, err := run(t, fn, excludingConnection([]string{"project/" + ownProject}, "folder/EXCL"),
				memberArgs("project:viewer"), server.handle)
			assertMemberChange(t, name+" "+tool, calls, err, refused, sent)
			if len(server.bad) > 0 {
				t.Errorf("%s %s: list queries %v", name, tool, server.bad)
			}
		}
		sent := tt.reads
		if !tt.refused {
			sent++
		}
		check("add", invokeMembersAdd, tt.refused, sent)
		check("set-role", invokeMembersSetRole, tt.refused, sent)
		check("remove", invokeMembersRemove, false, 1)
	}
}

// assertMemberChange expects either a refusal that names nothing and changes nothing, or one accepted change.
func assertMemberChange(t *testing.T, name string, calls []call, err error, refused bool, sent int) {
	t.Helper()
	changed := slices.ContainsFunc(calls, func(c call) bool { return c.method != http.MethodGet })
	if refused != isInvalidRequest(err) || refused != (err != nil) || changed == refused || len(calls) != sent {
		t.Errorf("%s: err = %v, %d calls", name, err, len(calls))
	}
	for _, hidden := range []string{"W_S", "EXCL", foreignProject} {
		if err != nil && strings.Contains(err.Error(), hidden) {
			t.Errorf("%s: the refusal names %s", name, hidden)
		}
	}
}

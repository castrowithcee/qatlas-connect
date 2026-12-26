package n8n

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// scopeServer is an instance whose project holds the folders
//
//	OUTER > INSIDE > SUB
//	        INSIDE > EXCL > BELOW
//	BESIDE
//
// and one workflow in each of them plus one at the top level, W_<folder> and W_TOP.
type scopeServer struct {
	t       *testing.T
	parents map[string]string // folder to parent
	place   map[string]string // workflow to the raw parentFolder member
	owner   string            // role of the share
	list    func() (*http.Response, error)
	after   string // raw parentFolder of a workflow after a change; empty keeps the requested one
	changed []string
}

func newScopeServer(t *testing.T) *scopeServer {
	s := &scopeServer{t: t, owner: "workflow:owner", parents: map[string]string{"OUTER": "", "INSIDE": "OUTER",
		"SUB": "INSIDE", "EXCL": "INSIDE", "BELOW": "EXCL", "BESIDE": ""}, place: map[string]string{"W_TOP": "null"}}
	for folder := range s.parents {
		s.place["W_"+folder] = fmt.Sprintf(`{"id":%q,"name":"name of %s"}`, folder, folder)
	}
	return s
}

func (s *scopeServer) workflow(id string) string {
	member := ""
	if s.place[id] != "" {
		member = `,"parentFolder":` + s.place[id]
	}
	return fmt.Sprintf(`{"id":%q,"name":"W","active":true,"nodes":[],"connections":{},"shared":[{"role":%q,`+
		`"projectId":%q}]%s}`, id, s.owner, ownProject, member)
}

func (s *scopeServer) path(folder string) []string {
	if folder == "" {
		return nil
	}
	return append(s.path(s.parents[folder]), "name of "+folder)
}

func (s *scopeServer) folderList(r *http.Request) (*http.Response, error) {
	full := strings.Contains(r.URL.Query().Get("select"), "path")
	if s.list != nil && !full {
		return s.list()
	}
	rows := []string{}
	for _, id := range sorted(s.parents) {
		path := ""
		if full {
			encoded, _ := json.Marshal(s.path(id))
			path = `,"path":` + string(encoded)
		}
		rows = append(rows, strings.TrimSuffix(folderBodyNamed(id, s.parents[id]), "}")+path+"}")
	}
	count := len(rows)
	if full {
		var skip, take int
		_, _ = fmt.Sscan(r.URL.Query().Get("skip"), &skip)
		_, _ = fmt.Sscan(r.URL.Query().Get("take"), &take)
		rows = rows[min(skip, count):min(skip+take, count)]
	}
	return jsonResponse(200, fmt.Sprintf(`{"count":%d,"data":[%s]}`, count, strings.Join(rows, ","))), nil
}

func folderBodyNamed(id, parent string) string {
	ref := "null"
	if parent != "" {
		ref = fmt.Sprintf(`{"id":%q,"name":"name of %s"}`, parent, parent)
	}
	return fmt.Sprintf(`{"id":%q,"name":"name of %s","parentFolder":%s}`, id, id, ref)
}

func sorted(m map[string]string) []string {
	keys := []string{}
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func (s *scopeServer) change(r *http.Request, id string) (*http.Response, error) {
	s.changed = append(s.changed, r.Method+" "+strings.TrimPrefix(r.URL.RequestURI(), apiPath))
	raw := []byte("{}")
	if r.Body != nil {
		raw, _ = io.ReadAll(r.Body)
	}
	var body map[string]json.RawMessage
	_ = json.Unmarshal(raw, &body)
	if parent := string(body["parentFolderId"]); parent != "" && parent != "null" {
		s.place[id] = `{"id":` + parent + `,"name":"moved"}`
	}
	if s.after != "" {
		s.place[id] = s.after
	}
	return jsonResponse(200, `{"id":"W_NEW"}`), nil
}

func (s *scopeServer) handle(r *http.Request) (*http.Response, error) {
	path := strings.TrimPrefix(r.URL.Path, apiPath)
	switch {
	case strings.HasPrefix(path, "/projects/"):
		if r.Method == http.MethodGet && strings.HasSuffix(path, "/folders") {
			return s.folderList(r)
		}
		s.changed = append(s.changed, r.Method+" "+path)
		_, id, found := strings.Cut(path, "/folders/")
		if !found {
			id = "NEW"
		}
		body := map[string]string{"parentFolderId": s.parents[id]}
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		return jsonResponse(200, folderBodyNamed(id, strings.Trim(body["parentFolderId"], "0"))), nil
	case strings.HasPrefix(path, "/executions"):
		return s.executions(r, strings.TrimPrefix(path, "/executions"))
	}
	id, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(path, "/workflows"), "/"), "/")
	switch {
	case r.Method == http.MethodPost && id == "":
		return s.change(r, "W_NEW")
	case r.Method != http.MethodGet:
		return s.change(r, id)
	case id != "":
		return jsonResponse(200, s.workflow(id)), nil
	}
	rows := []string{}
	for _, workflow := range sorted(s.place) {
		rows = append(rows, s.workflow(workflow))
	}
	return jsonResponse(200, workflowsPageJSONOf(rows...)), nil
}

// executions answers the list with two executions of every workflow, or one execution by its number.
func (s *scopeServer) executions(r *http.Request, rest string) (*http.Response, error) {
	if r.Method == http.MethodPost {
		s.changed = append(s.changed, rest)
		return jsonResponse(200, executionJSONOf(9, "W", "success")), nil
	}
	if rest != "" {
		var number int64
		_, _ = fmt.Sscan(strings.TrimPrefix(rest, "/"), &number)
		return jsonResponse(200, executionJSONOf(number, scopeWorkflows[number-1], "success")), nil
	}
	rows := []string{}
	for i, workflow := range slices.Concat(scopeWorkflows, scopeWorkflows) {
		rows = append(rows, executionJSONOf(int64(i+1), workflow, "success"))
	}
	return jsonResponse(200, executionsPageJSONOf(rows...)), nil
}

func requestCount(calls []call, suffix string) int {
	n := 0
	for _, c := range calls {
		if strings.HasSuffix(c.path, suffix) {
			n++
		}
	}
	return n
}

var scopeCases = []struct {
	name              string
	targets, excludes []string
	reachable         []string
}{
	{"folder", []string{"folder/INSIDE"}, nil, []string{"W_BELOW", "W_EXCL", "W_INSIDE", "W_SUB"}},
	{"folder and workflow", []string{"folder/SUB", "workflow/W_TOP"}, nil, []string{"W_SUB", "W_TOP"}},
	{"exclusion inside a target", []string{"folder/INSIDE"}, []string{"folder/EXCL"}, []string{"W_INSIDE", "W_SUB"}},
	{"exclusion above a target", []string{"folder/INSIDE"}, []string{"folder/OUTER"}, []string{}},
	{"exclusion over a named workflow", []string{"folder/INSIDE", "workflow/W_BELOW"}, []string{"folder/EXCL"},
		[]string{"W_INSIDE", "W_SUB"}},
	{"exclusion with workflow targets", []string{"workflow/W_BELOW", "workflow/W_TOP"}, []string{"folder/EXCL"},
		[]string{"W_TOP"}},
	{"excluded workflow in a target", []string{"folder/INSIDE"}, []string{"workflow/W_SUB", "folder/EXCL"},
		[]string{"W_INSIDE"}},
	{"exclusion alone", nil, []string{"folder/EXCL"},
		[]string{"W_BESIDE", "W_INSIDE", "W_OUTER", "W_SUB", "W_TOP"}},
}

const updateBody = `,"name":"W","nodes":[],"connections":{},"settings":{}}`

var workflowTools = map[string]invokeFunc{"get": invokeWorkflowsGet, "update": invokeWorkflowsUpdate,
	"activate": invokeWorkflowsActivate, "execution get": invokeExecutionsGet, "retry": invokeExecutionsRetry,
	"stop": invokeExecutionsStop, "executions of": invokeExecutionsList}

// scopeWorkflows are the workflows of scopeServer; execution n ran the nth of them.
var scopeWorkflows = []string{"W_BELOW", "W_BESIDE", "W_EXCL", "W_INSIDE", "W_OUTER", "W_SUB", "W_TOP"}

func workflowToolArguments(tool, workflow string) string {
	switch tool {
	case "update":
		return fmt.Sprintf(`{"workflow_id":%q`, workflow) + updateBody
	case "execution get", "retry", "stop":
		return fmt.Sprintf(`{"execution_id":%d}`, slices.Index(scopeWorkflows, workflow)+1)
	}
	return fmt.Sprintf(`{"workflow_id":%q}`, workflow)
}

func TestFolderScopeBoundsEveryWorkflowAndExecutionTool(t *testing.T) {
	for _, tt := range scopeCases {
		resolved := excludingConnection(tt.targets, tt.excludes...)
		for tool, fn := range workflowTools {
			for _, workflow := range scopeWorkflows {
				server := newScopeServer(t)
				_, calls, err := run(t, fn, resolved, workflowToolArguments(tool, workflow), server.handle)
				if n := requestCount(calls, "/folders"); n > 1 {
					t.Errorf("%s: %s of %s read the folders %d times", tt.name, tool, workflow, n)
				}
				if slices.Contains(tt.reachable, workflow) {
					if err != nil {
						t.Errorf("%s: %s of %s = %v", tt.name, tool, workflow, err)
					}
					continue
				}
				// A filter on an excluded workflow is an empty page, as before.
				if tool == "executions of" && slices.Contains(tt.excludes, "workflow/"+workflow) {
					continue
				}
				if !isInvalidRequest(err) || len(server.changed) != 0 ||
					!strings.HasSuffix(err.Error(), "outside the targets of this connection") {
					t.Errorf("%s: %s of %s = %v, changed %v", tt.name, tool, workflow, err, server.changed)
				}
			}
		}
	}
}

func TestFolderScopeFiltersTheLists(t *testing.T) {
	for _, tt := range scopeCases {
		resolved := excludingConnection(tt.targets, tt.excludes...)
		result, calls, err := run(t, invokeWorkflowsList, resolved, `{}`, newScopeServer(t).handle)
		var page WorkflowsPage
		if err != nil || json.Unmarshal([]byte(result), &page) != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		got := []string{}
		for _, w := range page.Workflows {
			got = append(got, w.ID)
			if w.ParentFolder != nil {
				t.Errorf("%s: folder reported without include_folder", tt.name)
			}
		}
		if !slices.Equal(got, tt.reachable) || requestCount(calls, "/folders") > 1 ||
			calls[0].query.Get("includeParentFolder") != "true" {
			t.Errorf("%s: workflows = %v, want %v; calls %v", tt.name, got, tt.reachable, calls)
		}

		result, calls, err = run(t, invokeExecutionsList, resolved, `{}`, newScopeServer(t).handle)
		var executions ExecutionsPage
		if err != nil || json.Unmarshal([]byte(result), &executions) != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		got = []string{}
		for _, e := range executions.Executions {
			got = append(got, e.WorkflowID)
		}
		if !slices.Equal(got, append(slices.Clone(tt.reachable), tt.reachable...)) {
			t.Errorf("%s: executions of %v, want %v", tt.name, got, tt.reachable)
		}
		for _, workflow := range scopeWorkflows {
			if requestCount(calls, "/workflows/"+workflow) > 1 {
				t.Errorf("%s: %s read more than once", tt.name, workflow)
			}
		}
	}
}

// Whatever cannot be placed is outside a target and inside an exclusion.
func TestFolderScopeFailsClosed(t *testing.T) {
	answer := func(status int, body string) func() (*http.Response, error) {
		return func() (*http.Response, error) { return jsonResponse(status, body), nil }
	}
	for name, tt := range map[string]struct {
		set     func(*scopeServer)
		failure bool
	}{
		"not reported":    {func(s *scopeServer) { s.place["W_INSIDE"] = "" }, false},
		"malformed":       {func(s *scopeServer) { s.place["W_INSIDE"] = `"INSIDE"` }, false},
		"no owner":        {func(s *scopeServer) { s.owner = "workflow:editor" }, false},
		"forbidden":       {func(s *scopeServer) { s.list = answer(403, `{}`) }, false},
		"no endpoint":     {func(s *scopeServer) { s.list = answer(404, `{}`) }, false},
		"unreadable":      {func(s *scopeServer) { s.list = answer(200, `{"data":[]}`) }, false},
		"incomplete":      {func(s *scopeServer) { s.list = answer(200, `{"count":3,"data":[]}`) }, false},
		"folder unknown":  {func(s *scopeServer) { delete(s.parents, "INSIDE") }, false},
		"parent unknown":  {func(s *scopeServer) { delete(s.parents, "OUTER") }, false},
		"circle":          {func(s *scopeServer) { s.parents["OUTER"] = "SUB" }, false},
		"rejected key":    {func(s *scopeServer) { s.list = answer(401, `{}`) }, true},
		"server error":    {func(s *scopeServer) { s.list = answer(500, `{}`) }, true},
		"connection lost": {func(s *scopeServer) { s.list = func() (*http.Response, error) { return nil, errUnclearTransport{} } }, true},
	} {
		for _, resolved := range []([]string){{"folder/INSIDE"}, nil} {
			excludes := []string{"folder/BESIDE"}
			if resolved != nil {
				excludes = nil
			}
			for tool, fn := range workflowTools {
				server := newScopeServer(t)
				tt.set(server)
				_, _, err := run(t, fn, excludingConnection(resolved, excludes...),
					workflowToolArguments(tool, "W_INSIDE"), server.handle)
				if err == nil || isInvalidRequest(err) == tt.failure || len(server.changed) != 0 {
					t.Errorf("%s, %v: %s = %v", name, resolved, tool, err)
				}
			}
			server := newScopeServer(t)
			tt.set(server)
			result, _, err := run(t, invokeWorkflowsList, excludingConnection(resolved, excludes...), `{}`, server.handle)
			if (err != nil) != tt.failure || strings.Contains(result, `"W_INSIDE"`) {
				t.Errorf("%s, %v: list = %s, %v", name, resolved, result, err)
			}
		}
	}
}

func TestFolderScopeReadsTheListOnlyWhenItDecides(t *testing.T) {
	for _, tt := range []struct {
		targets, excludes []string
		workflow          string
	}{
		{[]string{"folder/INSIDE", "workflow/W_BESIDE"}, nil, "W_BESIDE"},
		{[]string{"folder/INSIDE"}, nil, "W_TOP"},
		{nil, []string{"folder/EXCL"}, "W_TOP"},
	} {
		_, calls, _ := run(t, invokeWorkflowsActivate, excludingConnection(tt.targets, tt.excludes...),
			fmt.Sprintf(`{"workflow_id":%q}`, tt.workflow), newScopeServer(t).handle)
		if requestCount(calls, "/folders") != 0 {
			t.Errorf("%v %s: calls = %v", tt.targets, tt.workflow, calls)
		}
	}
	// A named workflow without a folder exclusion needs no read of its own for an execution either.
	_, calls, err := run(t, invokeExecutionsRetry, excludingConnection([]string{"folder/INSIDE", "workflow/W_BESIDE"}),
		workflowToolArguments("retry", "W_BESIDE"), newScopeServer(t).handle)
	if err != nil || len(calls) != 2 {
		t.Errorf("retry: %v, %v", err, calls)
	}
}

// Connections without a folder send what they sent before folders existed as targets.
func TestConnectionsWithoutFoldersKeepTheirRequests(t *testing.T) {
	const workflow, own = "GET /workflows/W_SUB?", "W_SUB"
	folders := "/projects/" + ownProject + "/folders"
	project := []string{"project/" + ownProject}
	for name, tt := range map[string]struct {
		fn                invokeFunc
		targets, excludes []string
		arguments         string
		want              []string
	}{
		"list": {invokeWorkflowsList, nil, []string{"workflow/W_TOP"}, `{}`, []string{"GET /workflows?limit=100"}},
		"get":  {invokeWorkflowsGet, project, nil, `{"workflow_id":"W_SUB"}`, []string{workflow}},
		"move": {invokeWorkflowsUpdate, []string{"workflow/W_SUB"}, nil,
			`{"workflow_id":"W_SUB","parent_folder_id":"BESIDE"` + updateBody,
			[]string{workflow, "PUT /workflows/W_SUB?", workflow}},
		"activate": {invokeWorkflowsActivate, project, nil, workflowToolArguments("activate", own),
			[]string{workflow, "POST /workflows/W_SUB/activate?", workflow}},
		"create": {invokeWorkflowsCreate, nil, nil, `{"parent_folder_id":"BESIDE"` + updateBody,
			[]string{"POST /workflows?", "GET /workflows/W_NEW?"}},
		"executions": {invokeExecutionsList, []string{"workflow/W_SUB"}, nil, `{}`, []string{"GET /executions?limit=100"}},
		"retry": {invokeExecutionsRetry, []string{"workflow/W_SUB"}, nil, workflowToolArguments("retry", own),
			[]string{"GET /executions/6?", "POST /executions/6/retry?"}},
		"folder get": {invokeFoldersGet, project, nil, folderArgs(`,"folder_id":"SUB"`), []string{"GET " + folders + "/SUB?"}},
		"folder move": {invokeFoldersUpdate, project, nil, folderArgs(`,"folder_id":"SUB","parent_folder_id":"INSIDE"`),
			[]string{"PATCH " + folders + "/SUB?"}},
		"folder delete": {invokeFoldersDelete, project, nil, folderArgs(`,"folder_id":"SUB"`),
			[]string{"DELETE " + folders + "/SUB?"}},
		"project delete": {invokeProjectsDelete, project, nil, folderArgs(""),
			[]string{"DELETE /projects/" + ownProject + "?"}},
	} {
		_, calls, err := run(t, tt.fn, excludingConnection(tt.targets, tt.excludes...), tt.arguments,
			newScopeServer(t).handle)
		got := []string{}
		for _, c := range calls {
			got = append(got, c.method+" "+strings.TrimPrefix(c.path, apiPath)+"?"+c.query.Encode())
		}
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v, sent %q, want %q", name, err, got, tt.want)
		}
	}
}

func TestWorkflowsCreateStaysInTheFolderBoundary(t *testing.T) {
	inside, exclusion := []string{"folder/INSIDE"}, []string{"folder/EXCL"}
	projectToo := append([]string{"project/" + ownProject}, inside...)
	for name, tt := range map[string]struct {
		targets, excludes []string
		arguments         string
		created           bool
	}{
		"target folder":         {inside, nil, `{"parent_folder_id":"INSIDE"`, true},
		"subfolder":             {inside, nil, `{"parent_folder_id":"SUB"`, true},
		"with a workflow":       {append([]string{"workflow/W_TOP"}, inside...), nil, `{"parent_folder_id":"SUB"`, true},
		"in a project":          {projectToo, nil, `{"project_id":"` + ownProject + `","parent_folder_id":"SUB"`, true},
		"project missing":       {projectToo, nil, `{"parent_folder_id":"SUB"`, false},
		"beside":                {inside, nil, `{"parent_folder_id":"BESIDE"`, false},
		"unknown":               {inside, nil, `{"parent_folder_id":"NOWHERE"`, false},
		"top level":             {inside, nil, `{"parent_folder_id":null`, false},
		"top level by name":     {inside, nil, `{"parent_folder_id":"0"`, false},
		"no folder":             {inside, nil, `{"static_data":{}`, false},
		"excluded in a target":  {inside, exclusion, `{"parent_folder_id":"BELOW"`, false},
		"excluded":              {nil, exclusion, `{"parent_folder_id":"EXCL"`, false},
		"beside an exclusion":   {nil, exclusion, `{"parent_folder_id":"SUB"`, true},
		"top level, exclusion":  {nil, exclusion, `{"static_data":{}`, true},
		"workflow targets only": {[]string{"workflow/W_TOP"}, nil, `{"parent_folder_id":"SUB"`, false},
	} {
		server := newScopeServer(t)
		server.place["W_NEW"] = "null"
		_, _, err := run(t, invokeWorkflowsCreate, excludingConnection(tt.targets, tt.excludes...),
			tt.arguments+updateBody, server.handle)
		if tt.created != (err == nil) || tt.created != (len(server.changed) == 1) || !tt.created && !isInvalidRequest(err) {
			t.Errorf("%s: %v, changed %v", name, err, server.changed)
		}
	}
	// n8n placed it elsewhere: the change happened, but nothing of the workflow is given out.
	for _, after := range []string{"null", `{"id":"BESIDE"}`} {
		server := newScopeServer(t)
		server.after = after
		result, _, err := run(t, invokeWorkflowsCreate, excludingConnection(inside),
			`{"parent_folder_id":"SUB"`+updateBody, server.handle)
		if classOf(err) != provider.ClassProviderError || strings.Contains(result, "W_NEW") {
			t.Errorf("placed at %s: %s, %v", after, result, err)
		}
	}
}

func TestWorkflowsMoveStaysInTheFolderBoundary(t *testing.T) {
	inside, exclusion := []string{"folder/INSIDE"}, []string{"folder/EXCL"}
	named := append([]string{"workflow/W_BESIDE"}, inside...)
	for name, tt := range map[string]struct {
		targets, excludes []string
		workflow, folder  string
		moved             bool
	}{
		"inside":                    {inside, nil, "W_INSIDE", `"SUB"`, true},
		"out":                       {inside, nil, "W_INSIDE", `"BESIDE"`, false},
		"to the top level":          {inside, nil, "W_INSIDE", `null`, false},
		"named workflow in":         {named, nil, "W_BESIDE", `"SUB"`, true},
		"named workflow out":        {named, nil, "W_BESIDE", `"OUTER"`, false},
		"named workflow to the top": {named, nil, "W_BESIDE", `null`, false},
		"into an exclusion":         {nil, exclusion, "W_INSIDE", `"BELOW"`, false},
		"beside an exclusion":       {nil, exclusion, "W_INSIDE", `"BESIDE"`, true},
		"to the top, exclusion":     {nil, exclusion, "W_INSIDE", `null`, true},
	} {
		server := newScopeServer(t)
		if tt.folder == "null" {
			server.after = "null"
		}
		_, calls, err := run(t, invokeWorkflowsUpdate, excludingConnection(tt.targets, tt.excludes...),
			fmt.Sprintf(`{"workflow_id":%q,"parent_folder_id":%s`, tt.workflow, tt.folder)+updateBody, server.handle)
		if tt.moved != (err == nil) || tt.moved != (len(server.changed) == 1) || !tt.moved && !isInvalidRequest(err) ||
			requestCount(calls, "/folders") > 1 {
			t.Errorf("%s: %v, changed %v", name, err, server.changed)
		}
	}
	// Someone moved the workflow out while the change ran: it is not given out.
	for tool, fn := range map[string]invokeFunc{"update": invokeWorkflowsUpdate, "activate": invokeWorkflowsActivate} {
		server := newScopeServer(t)
		server.after = `{"id":"BESIDE"}`
		result, _, err := run(t, fn, excludingConnection(inside), workflowToolArguments(tool, "W_INSIDE"), server.handle)
		if classOf(err) != provider.ClassProviderError || strings.Contains(result, "W_INSIDE") {
			t.Errorf("%s: %s, %v", tool, result, err)
		}
	}
}

func TestParentFolderNameIsGivenOutOnlyInsideTheBoundary(t *testing.T) {
	resolved := excludingConnection([]string{"folder/INSIDE", "workflow/W_BESIDE", "workflow/W_SUB"})
	for workflow, want := range map[string]string{
		"W_BESIDE": `"parent_folder":{"id":"BESIDE"}`,
		"W_SUB":    `"parent_folder":{"id":"SUB","name":"name of SUB"}`,
		"W_INSIDE": `"parent_folder":{"id":"INSIDE","name":"name of INSIDE"}`,
	} {
		result, _, err := run(t, invokeWorkflowsGet, resolved, fmt.Sprintf(`{"workflow_id":%q}`, workflow),
			newScopeServer(t).handle)
		list, calls, listErr := run(t, invokeWorkflowsList, resolved, `{"include_folder":true}`, newScopeServer(t).handle)
		if err != nil || listErr != nil || !strings.Contains(result, want) || !strings.Contains(list, want) ||
			requestCount(calls, "/folders") != 1 {
			t.Errorf("%s: %v %v %s %s", workflow, err, listErr, result, list)
		}
	}
}

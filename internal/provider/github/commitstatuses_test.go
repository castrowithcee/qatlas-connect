package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const documentedCommitStatus = `{"url":"` + relRepo + `/statuses/` + relSHA + `","avatar_url":` +
	`"https://github.com/images/error/hubot_happy.gif","id":1,"node_id":"MDY6U3RhdHVzMQ==","state":"success",` +
	`"description":"Build has completed successfully","target_url":"https://ci.example.com/1000/output",` +
	`"context":"continuous-integration/example","created_at":"2012-07-20T01:19:13Z",` +
	`"updated_at":"2012-07-20T01:19:13Z","creator":` + documentedAccount + `}`

const documentedCombinedStatus = `{"state":"success","statuses":[{"url":"` + relRepo + `/statuses/` + relSHA +
	`","avatar_url":"https://github.com/images/error/hubot_happy.gif","id":1,"node_id":"MDY6U3RhdHVzMQ==",` +
	`"state":"success","description":"Build has completed successfully",` +
	`"target_url":"https://ci.example.com/1000/output","context":"continuous-integration/example",` +
	`"created_at":"2012-07-20T01:19:13Z","updated_at":"2012-07-20T01:19:13Z"}],"sha":"` + relSHA + `",` +
	`"total_count":2,"repository":{"id":1296269,"node_id":"MDEwOlJlcG9zaXRvcnkxMjk2MjY5","name":"example",` +
	`"full_name":"octo-org/example","private":false,"html_url":"https://github.com/octo-org/example"},` +
	`"commit_url":"` + relRepo + `/commits/` + relSHA + `","url":"` + relRepo + `/commits/` + relSHA + `/status"}`

func TestCommitStatusesAreListed(t *testing.T) {
	f, core := cannedCore(t, `[`+documentedCommitStatus+`]`, true, relationConfig)
	got, err := invoke(t, core, commitStatusesList.ID, "repo", `{"ref":"main"}`, false)
	if err != nil {
		t.Fatal(err)
	}
	coversSchema(t, commitStatusesList.ID, got)
	request := lastRequest(t, f)
	if query, _ := url.ParseQuery(request.query); request.path != "/api/v3/repos/octo-org/example/commits/main/statuses" ||
		query.Get("per_page") != "30" || query.Get("page") != "1" {
		t.Errorf("request = %+v", request)
	}
	wantMembers(t, "status", members(t, got, "statuses", "#0"), map[string]string{
		"id": `1`, "node_id": `"MDY6U3RhdHVzMQ=="`, "state": `"success"`,
		"description": `"Build has completed successfully"`, "context": `"continuous-integration/example"`,
		"created_at": `"2012-07-20T01:19:13Z"`, "updated_at": `"2012-07-20T01:19:13Z"`, "creator": accountWant,
		"links": `{"url":"` + relRepo + `/statuses/` + relSHA + `","target_url":"https://ci.example.com/1000/output",` +
			`"avatar_url":"https://github.com/images/error/hubot_happy.gif"}`,
	})
	var page struct {
		HasMore    bool   `json:"has_more"`
		NextCursor string `json:"next_cursor"`
	}
	if json.Unmarshal(got, &page) != nil || !page.HasMore {
		t.Fatalf("page = %s, want a continuation", got)
	}
	if _, err := invoke(t, core, commitStatusesList.ID, "repo", `{"ref":"main","cursor":"`+page.NextCursor+`"}`, false); err != nil {
		t.Fatal(err)
	}
	if query, _ := url.ParseQuery(lastRequest(t, f).query); query.Get("page") != "2" {
		t.Errorf("continuation query = %v", query)
	}
	before := len(f.recorded())
	if _, err := invoke(t, core, commitStatusesList.ID, "repo", `{"ref":"dev","cursor":"`+page.NextCursor+`"}`, false); !isInvalidRequest(err) {
		t.Errorf("a cursor of another ref = %v, want an invalid request", err)
	}
	if len(f.recorded()) != before {
		t.Errorf("a refused cursor reached GitHub")
	}
}

func TestCombinedCommitStatusReportsEveryDocumentedMember(t *testing.T) {
	f, core := cannedCore(t, documentedCombinedStatus, false, relationConfig)
	got, err := invoke(t, core, commitStatusesGetCombined.ID, "repo", `{"ref":"`+relSHA+`"}`, false)
	if err != nil {
		t.Fatal(err)
	}
	coversSchema(t, commitStatusesGetCombined.ID, got)
	if path := lastRequest(t, f).path; path != "/api/v3/repos/octo-org/example/commits/"+relSHA+"/status" {
		t.Errorf("path = %q", path)
	}
	wantMembers(t, "combined", members(t, got), map[string]string{
		"ref": `"` + relSHA + `"`, "sha": `"` + relSHA + `"`, "state": `"success"`, "total_count": `2`,
		"links": `{"url":"` + relRepo + `/commits/` + relSHA + `/status","commit_url":"` + relRepo + `/commits/` + relSHA + `"}`,
	})
	wantMembers(t, "status", members(t, got, "statuses", "#0"), map[string]string{
		"id": `1`, "state": `"success"`, "context": `"continuous-integration/example"`,
	})
	wantMembers(t, "repository", members(t, got, "repository_detail"), map[string]string{
		"id": `1296269`, "full_name": `"octo-org/example"`, "private": `false`,
	})
}

func TestCombinedCommitStatusShowsAnUnboundRepositoryByIdentifiersOnly(t *testing.T) {
	body := strings.Replace(documentedCombinedStatus, `"full_name":"octo-org/example"`, `"full_name":"someone/else"`, 1)
	_, core := cannedCore(t, body, false, relationConfig)
	got, err := invoke(t, core, commitStatusesGetCombined.ID, "repo", `{"ref":"main"}`, false)
	if err != nil {
		t.Fatal(err)
	}
	repository := members(t, got, "repository_detail")
	if _, ok := repository["name"]; ok {
		t.Errorf("repository = %v, want identifiers only", repository)
	}
}

func TestCommitStatusReadsRefuseBadInputAndBadAnswers(t *testing.T) {
	f, core := cannedCore(t, `[{"state":"success"}]`, false, relationConfig)
	for _, id := range []string{commitStatusesList.ID, commitStatusesGetCombined.ID} {
		for _, argument := range []string{`{}`, `{"ref":"a b"}`, `{"ref":"main","state":"success"}`} {
			if _, err := invoke(t, core, id, "repo", argument, false); !isInvalidRequest(err) {
				t.Errorf("%s %s = %v, want an invalid request", id, argument, err)
			}
		}
	}
	if len(f.recorded()) != 0 {
		t.Errorf("a refused request reached GitHub")
	}
	if _, err := invoke(t, core, commitStatusesList.ID, "repo", `{"ref":"main"}`, false); classOf(err) != provider.ClassInvalidResponse {
		t.Errorf("a status without id = %v, want an invalid response", err)
	}
}

func TestCommitStatusReadNamesTheRightsOfARefusal(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
		f := &fakeGitHub{failure: func(w http.ResponseWriter, r *http.Request) bool {
			w.WriteHeader(status)
			fmt.Fprint(w, `{"message":"refused"}`)
			return true
		}}
		red := &redact.Redactor{}
		core := application.New(registry(t), relationConfig(serve(t, f)), resolver(red, nil), red)
		_, err := invoke(t, core, commitStatusesList.ID, "repo", `{"ref":"main"}`, false)
		if err == nil {
			t.Fatalf("status %d: no error", status)
		}
		if status == http.StatusForbidden && !strings.Contains(err.Error(), "Commit statuses: read") {
			t.Errorf("403 = %v, want the rights named", err)
		}
	}
}

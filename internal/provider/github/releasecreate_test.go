package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// serveCreatedRelease answers a create, linking a discussion only for a published release with a category.
func serveCreatedRelease(t *testing.T) (*fakeGitHub, string) {
	t.Helper()
	f := &fakeGitHub{}
	f.failure = func(w http.ResponseWriter, req *http.Request) bool {
		requests := f.recorded()
		body := requests[len(requests)-1].body
		release := fakeRelease{id: 900, tag: "v1", draft: body["draft"] == true}
		answer := releaseJSONOf(release)
		if body["discussion_category_name"] != nil && !release.draft {
			answer = `{"discussion_url":"https://github.com/octo-org/example/discussions/1",` + answer[1:]
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, answer)
		return true
	}
	return f, serve(t, f)
}

func TestReleaseCreateSendsTheDiscussionCategoryAndNamesAMissingDiscussion(t *testing.T) {
	f, base := serveCreatedRelease(t)
	red := &redact.Redactor{}
	core := application.New(registry(t), coreChangeConfig(base), resolver(red, nil), red)

	for _, tt := range []struct {
		arguments  string
		want       map[string]any
		notApplied []string
	}{
		{`{"tag":"v1"}`, map[string]any{"tag_name": "v1"}, nil},
		{`{"tag":"v1","discussion_category_name":"Announcements"}`,
			map[string]any{"tag_name": "v1", "discussion_category_name": "Announcements"}, nil},
		{`{"tag":"v1","draft":true,"discussion_category_name":"Announcements"}`,
			map[string]any{"tag_name": "v1", "draft": true, "discussion_category_name": "Announcements"},
			[]string{"discussion_category_name"}},
	} {
		before := len(f.recorded())
		result, err := invoke(t, core, releasesCreate.ID, "repo", tt.arguments, true)
		if err != nil {
			t.Errorf("%s = %v", tt.arguments, err)
			continue
		}
		requests := f.recorded()[before:]
		if len(requests) != 1 || requests[0].method != http.MethodPost || !reflect.DeepEqual(requests[0].body, tt.want) {
			t.Errorf("%s sent %+v, want one POST of %v", tt.arguments, requests, tt.want)
		}
		var created ReleaseCreated
		if err := json.Unmarshal(result, &created); err != nil || !reflect.DeepEqual(created.NotApplied, tt.notApplied) {
			t.Errorf("%s answered %s, %v, want not_applied %v", tt.arguments, result, err, tt.notApplied)
		}
	}
}

func TestReleaseCreateRefusesABlankDiscussionCategoryBeforeIO(t *testing.T) {
	f, base := serveCreatedRelease(t)
	red := &redact.Redactor{}
	reads := 0
	core := application.New(registry(t), coreChangeConfig(base), resolver(red, &reads), red)

	for _, category := range []string{"", "  ", `a\nb`} {
		_, err := invoke(t, core, releasesCreate.ID, "repo",
			`{"tag":"v1","discussion_category_name":"`+category+`"}`, true)
		if !isInvalidRequest(err) || reads != 0 || len(f.recorded()) != 0 {
			t.Errorf("%q = %v, want a refusal before any request", category, err)
		}
	}
}

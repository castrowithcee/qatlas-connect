package infomaniakchat

import (
	"net/http"
	"strings"
	"testing"
)

func TestMembersAddSendsPostRootIDOnlyForARootOfTheChannel(t *testing.T) {
	const root, reply, foreign, gone = "post00000000000000000r0a", "post00000000000000000r0b",
		"post00000000000000000r0c", "post00000000000000000r0d"
	posts := map[string]string{
		root:    postJSONOf(root, chanA, "", "user1", "x", 1),
		reply:   postJSONOf(reply, chanA, root, "user1", "x", 1),
		foreign: postJSONOf(foreign, chanC, "", "user1", "x", 1),
		gone:    strings.Replace(postJSONOf(gone, chanA, "", "user1", "x", 1), `"edit_at":0`, `"delete_at":2`, 1),
	}
	f := memberFixtureWith(t, func(r *http.Request) (*http.Response, error) {
		return jsonResponse(201, addedAnswer(chanA, userInA)), nil
	})
	var calls []call
	f.users.t = t
	env := newEnvironment(t, &calls, func(r *http.Request) (*http.Response, error) {
		if id, ok := strings.CutPrefix(r.URL.Path, "/api/v4/posts/"); ok && r.Method == http.MethodGet {
			return jsonResponse(200, posts[id]), nil
		}
		return f.handle(r)
	})
	args := func(id string) string {
		return `{"channel_id":"` + chanA + `","user_ids":["` + userInA + `"],"post_root_id":"` + id + `"}`
	}

	if _, err := env.confirmed(channelsMembersAdd.ID, "members", args(root)); err != nil {
		t.Fatalf("invoke() = %v", err)
	}
	want := `{"post_root_id":"` + root + `","user_ids":["` + userInA + `"]}`
	if got := calls[len(calls)-1].body; got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}

	for _, id := range []string{reply, foreign, gone} {
		calls = nil
		_, err := env.confirmed(channelsMembersAdd.ID, "members", args(id))
		if !isInvalidRequest(err) || strings.Contains(err.Error(), id) || countMethod(calls, http.MethodPost) != 0 {
			t.Fatalf("%s: err = %v, calls = %+v", id, err, calls)
		}
	}

	calls, *env.reads = nil, 0
	if _, err := env.confirmed(channelsMembersAdd.ID, "members", args("../x")); !isInvalidRequest(err) ||
		len(calls) != 0 || *env.reads != 0 {
		t.Fatalf("err = %v, calls = %+v, want a local refusal", err, calls)
	}
}

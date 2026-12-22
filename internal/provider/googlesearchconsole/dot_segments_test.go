package googlesearchconsole

import (
	"net/http"
	"testing"
)

func TestAddressesWithDotSegmentsAreRefusedBeforeAnyRequest(t *testing.T) {
	env := newEnvironment(t, nil)
	for _, path := range []string{"jobs/../a", "jobs/./a", "jobs/..", "jobs/.", "jobs/%2e%2e/a", "jobs/%2E%2E/a",
		"jobs/.%2e/a", "jobs/%2e/a", "jobs/..%2fa", "jobs/..%5Ca", "../a"} {
		address := "https://www.example.com/" + path
		for _, c := range []struct{ id, connection, args string }{
			{sitesAddID, "edit", `{"site_url":"` + address + `/"}`},
			{sitemapsSubmitID, "editprefix", `{"feedpath":"` + address + `"}`},
			{sitemapsDeleteID, "edit", `{"site_url":"sc-domain:example.com","feedpath":"` + address + `"}`},
			{indexingPublishID, "indexprefix", `{"url":"` + address + `","type":"URL_UPDATED"}`},
			{indexingPublishBatchID, "index", notificationsArgument([]string{jobURL, address}, urlUpdated)},
			{indexingMetadataID, "all", `{"url":"` + address + `"}`},
			{urlInspectionID, "domain", `{"inspection_url":"` + address + `"}`},
		} {
			if _, err := env.change(t, c.id, c.connection, c.args); err == nil {
				t.Errorf("%s accepted %s", c.id, c.args)
			}
		}
	}
	if calls, grants := env.fake.calls(); len(calls) != 0 || grants != 0 {
		t.Fatalf("%d requests and %d grants, want none", len(calls), grants)
	}
}

func TestAddressesWithDotsInsideASegmentAreAccepted(t *testing.T) {
	env := newEnvironment(t, nil)
	env.fake.answer = reply(http.StatusOK, `{}`)
	for _, path := range []string{"..a", "a..", ".well-known/a", "a.b/c", "...", "a?next=/../b"} {
		if _, err := env.change(t, indexingPublishID, "indexprefix",
			`{"url":"https://www.example.com/`+path+`","type":"URL_UPDATED"}`); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
}

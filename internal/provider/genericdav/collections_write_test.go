package genericdav

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

const (
	workPath = calHome + "work/"
	mainPath = bookHome + "main/"
	newPath  = calHome + "new/"
)

var manageTargets = []string{"calendar/work", "calendar/new", "calendar/inbox", "calendar/tasks",
	"addressbook/main", "addressbook/new"}

func patched(path string, props ...string) reply {
	return reply{207, multistatus(linkXML(path, props...)), ""}
}

// manageWrites returns the requests that change a collection.
func manageWrites(f *fake) []recorded {
	var out []recorded
	for _, r := range f.requests() {
		if r.method != http.MethodGet && r.method != "PROPFIND" {
			out = append(out, r)
		}
	}
	return out
}

func manageFake(t *testing.T, extra map[string]reply) *fake {
	t.Helper()
	replies := map[string]reply{
		"MKCALENDAR *": {201, "", ""}, "MKCOL *": {201, "", ""}, "DELETE *": {204, "", ""},
	}
	for key, answer := range extra {
		replies[key] = answer
	}
	return newFake(t, serverOf(replies))
}

func TestCreateOfACollectionSendsOneEscapedRequest(t *testing.T) {
	for _, tc := range []struct {
		handler capability.Handler
		args    string
		method  string
		path    string
		parts   []string
	}{
		{tools.CalendarsCreate, `{"calendar":"new","name":"A <b> & \"c\"","description":"</d:prop>","color":"#aabbcc"}`,
			"MKCALENDAR", newPath, []string{"A &lt;b&gt; &amp;", "&lt;/d:prop&gt;", "#AABBCC"}},
		{tools.AddressbooksCreate, `{"addressbook":"new","name":"<x/>"}`,
			"MKCOL", bookHome + "new/", []string{"&lt;x/&gt;", "<c:addressbook/>"}},
	} {
		f := manageFake(t, nil)
		if _, err := invoke(t, f, tc.handler, manageTargets, tc.args); err != nil {
			t.Fatalf("%s: %v", tc.method, err)
		}
		sent := manageWrites(f)
		if len(sent) != 1 || sent[0].method != tc.method || sent[0].path != tc.path {
			t.Fatalf("writes = %+v", sent)
		}
		for _, part := range tc.parts {
			if !strings.Contains(sent[0].body, part) {
				t.Errorf("body lacks %q: %s", part, sent[0].body)
			}
		}
	}
}

func TestCreateOutsideTheTargetsReadsNoSecretAndSendsNothing(t *testing.T) {
	f := manageFake(t, nil)
	_, err := invoke(t, f, tools.CalendarsCreate, manageTargets, `{"calendar":"other","name":"Secretive"}`)
	if classOfErr(err) != provider.ClassPermission || !strings.Contains(err.Error(), "calendar/ID") ||
		strings.Contains(err.Error(), "other") || strings.Contains(err.Error(), "Secretive") || len(f.requests()) != 0 {
		t.Errorf("err = %v, requests = %+v", err, f.requests())
	}
}

func TestManagementRefusalsChangeNothing(t *testing.T) {
	inbox := `<d:response><d:href>` + calHome + `inbox/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/>` +
		`<c:schedule-inbox/></d:resourcetype><c:schedule-default-calendar-URL><d:href>` + workPath +
		`</d:href></c:schedule-default-calendar-URL></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`
	withDefault := map[string]reply{calHome: {207, multistatus(collectionXML(workPath, "c:calendar", "Work"), inbox), ""}}
	for name, tc := range map[string]struct {
		handler capability.Handler
		args    string
		extra   map[string]reply
		want    string
	}{
		"existing":     {tools.CalendarsCreate, `{"calendar":"work","name":"W"}`, nil, "already exists"},
		"wrong kind":   {tools.CalendarsDelete, `{"calendar":"inbox","name":""}`, withDefault, "not of the kind"},
		"absent":       {tools.CalendarsUpdate, `{"calendar":"new","name":"W"}`, nil, "no such calendar"},
		"default":      {tools.CalendarsDelete, `{"calendar":"work","name":"Work"}`, withDefault, "default calendar"},
		"other name":   {tools.CalendarsDelete, `{"calendar":"work","name":"Home"}`, nil, "not the current display name"},
		"nothing":      {tools.CalendarsUpdate, `{"calendar":"work"}`, nil, "is required"},
		"color":        {tools.AddressbooksUpdate, `{"addressbook":"main","color":"#000000"}`, nil, "only a calendar"},
		"control name": {tools.CalendarsUpdate, `{"calendar":"work","name":"a\nb"}`, nil, "name must be"},
		"not offered": {tools.CalendarsCreate, `{"calendar":"new","name":"N"}`,
			map[string]reply{"MKCALENDAR *": {405, "", ""}}, "does not offer"},
		"not implemented": {tools.AddressbooksCreate, `{"addressbook":"new","name":"N"}`,
			map[string]reply{"MKCOL *": {501, "", ""}}, "does not offer"},
		"forbidden": {tools.CalendarsCreate, `{"calendar":"new","name":"N"}`,
			map[string]reply{"MKCALENDAR *": {403, "", ""}}, "nothing was created"},
		"no home set": {tools.AddressbooksCreate, `{"addressbook":"new","name":"N"}`, map[string]reply{
			principalPath:          patched(principalPath, prop("c:calendar-home-set", calHome)),
			"/.well-known/carddav": {status: 404}}, "offers no address books"},
	} {
		t.Run(name, func(t *testing.T) {
			f := manageFake(t, tc.extra)
			_, err := invoke(t, f, tc.handler, manageTargets, tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			sent := manageWrites(f)
			refused := tc.extra["MKCALENDAR *"].status != 0 || tc.extra["MKCOL *"].status != 0
			if refused && len(sent) != 1 || !refused && len(sent) != 0 || strings.Contains(err.Error(), "may have") {
				t.Errorf("writes = %+v, err = %v", sent, err)
			}
		})
	}
}

func TestANameMismatchReportsTheCurrentNameApart(t *testing.T) {
	f := manageFake(t, nil)
	_, err := invoke(t, f, tools.AddressbooksDelete, manageTargets, `{"addressbook":"main","name":"Old"}`)
	var failure *provider.Error
	if !errors.As(err, &failure) || strings.Contains(failure.Message, "Main") || failure.Original == nil ||
		failure.Original.Entries[0].Message != "Main" || len(manageWrites(f)) != 0 {
		t.Errorf("err = %v, %+v", err, failure)
	}
}

func TestDeleteOfACollectionSendsOneDelete(t *testing.T) {
	unnamed := map[string]reply{calHome: {207, multistatus(collectionXML(workPath, "c:calendar", "")), ""}}
	for args, extra := range map[string]map[string]reply{
		`{"calendar":"work","name":"Work"}`: nil, `{"calendar":"work","name":""}`: unnamed,
	} {
		f := manageFake(t, extra)
		if _, err := invoke(t, f, tools.CalendarsDelete, manageTargets, args); err != nil {
			t.Fatalf("delete = %v", err)
		}
		if sent := manageWrites(f); len(sent) != 1 || sent[0].method != http.MethodDelete || sent[0].path != workPath {
			t.Errorf("writes = %+v", sent)
		}
	}
}

func TestUpdateReportsWhatTheServerRefused(t *testing.T) {
	const args = `{"calendar":"work","name":"N","description":""}`
	for name, tc := range map[string]struct {
		answer reply
		want   string
	}{
		"all":    {patched(workPath, "<d:displayname/>", "<c:calendar-description/>"), ""},
		"partly": {patched(workPath, "<d:displayname/>"), "changed the name but refused the change of description"},
		"none":   {patched(workPath), "nothing was changed"},
		"5xx":    {reply{status: 502}, "may have taken effect"},
		"201":    {reply{status: 201}, "may have taken effect"},
		"broken": {reply{207, "<x", ""}, "may have taken effect"},
	} {
		t.Run(name, func(t *testing.T) {
			f := manageFake(t, map[string]reply{"PROPPATCH *": tc.answer})
			_, err := invoke(t, f, tools.CalendarsUpdate, manageTargets, args)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("err = %v", err)
			}
			sent := manageWrites(f)
			if len(sent) != 1 || !strings.Contains(sent[0].body, "<d:remove><d:prop><c:calendar-description/>") {
				t.Errorf("writes = %+v", sent)
			}
		})
	}
}

func TestAnUnclearCreateOrDeleteIsNeverRepeated(t *testing.T) {
	for name, tc := range map[string]struct {
		handler capability.Handler
		args    string
		method  string
		status  int
	}{
		"create 500": {tools.CalendarsCreate, `{"calendar":"new","name":"N"}`, "MKCALENDAR", 500},
		"create 207": {tools.AddressbooksCreate, `{"addressbook":"new","name":"N"}`, "MKCOL", 207},
		"delete 207": {tools.CalendarsDelete, `{"calendar":"work","name":"Work"}`, "DELETE", 207},
		"delete 503": {tools.AddressbooksDelete, `{"addressbook":"main","name":"Main"}`, "DELETE", 503},
		"delete 202": {tools.CalendarsDelete, `{"calendar":"work","name":"Work"}`, "DELETE", 202},
	} {
		t.Run(name, func(t *testing.T) {
			f := manageFake(t, map[string]reply{tc.method + " *": {status: tc.status}})
			_, err := invoke(t, f, tc.handler, manageTargets, tc.args)
			if err == nil || !strings.Contains(err.Error(), "may have taken effect") || len(manageWrites(f)) != 1 {
				t.Errorf("err = %v, writes = %+v", err, manageWrites(f))
			}
		})
	}
}

func TestTheDeleteSummaryComesFromTheArgumentsAlone(t *testing.T) {
	got := deleteSummary(calendarWrite)([]byte(`{"calendar":"work","name":"Work"}`))
	want := `Delete the calendar "work" with the display name "Work" and ALL events and tasks in it, for good`
	if got != want {
		t.Errorf("summary = %q", got)
	}
}

package cli

import (
	"fmt"
	"net/http"
	"regexp"
)

var boundaryBaserow = &boundaryProvider{answers: []boundaryAnswer{replyTo(`GET \S+/tables/all-tables/`,
	`[{"id":1,"name":"Other","order":0,"database_id":2}]`)}, cases: []boundaryCase{{name: "table",
	targets: []string{"table/990001", "database/990002"}, control: []string{"*"},
	marks: []string{"990001", "990002"}}}}

// boundaryBookStack completes the arguments the schema alone gives, since most tools have no example.
var boundaryBookStack = &boundaryProvider{
	answers: []boundaryAnswer{
		replyTo(`GET \S+/image-gallery/(\d+)`, `{"id":$1,"name":"Cover","type":"gallery","uploaded_to":1}`),
		replyTo(`GET \S+/attachments\?`, `{"data":[{"id":1,"name":"Offer","uploaded_to":1}],"total":1}`),
		replyTo(`GET \S+/(attachments|comments|pages|chapters|books)/(\d+)`,
			`{"id":$2,"name":"Other","uploaded_to":1,"book_id":1,"page_id":1,"commentable_id":1}`),
	},
	fix: map[string]string{
		"bookstack.attachments.link":   `{"link":"https://example.com/offer"}`,
		"bookstack.attachments.update": `{"name":"Offer"}`,
		"bookstack.books.set-cover":    `{"local_path":"~/uploads/cover.png"}`,
		"bookstack.books.update":       `{"name":"Handbook"}`,
		"bookstack.chapters.update":    `{"name":"Basics"}`,
		"bookstack.comments.update":    `{"html":"<p>Done</p>"}`,
		"bookstack.images.replace":     `{"local_path":"~/uploads/cover.png"}`,
		"bookstack.images.upload":      `{"local_path":"~/uploads/cover.png"}`,
		"bookstack.imports.upload":     `{"local_path":"~/uploads/handbook.zip"}`,
		"bookstack.pages.update":       `{"name":"Start"}`,
		"bookstack.shelves.set-cover":  `{"local_path":"~/uploads/cover.png"}`,
		"bookstack.shelves.update":     `{"name":"Handbooks"}`,
	},
	cases: []boundaryCase{{name: "content",
		targets: []string{"shelf/990001", "book/990002", "chapter/990003", "page/990004"},
		marks:   []string{"990001", "990002", "990003", "990004"}}}}

var boundaryDAV = &boundaryProvider{cases: []boundaryCase{{name: "collection",
	targets: []string{"calendar/boundary", "addressbook/boundary"},
	control: []string{"calendar/work", "calendar/tasks", "addressbook/main"}, marks: []string{"boundary"}}}}

var boundaryExcalidraw = &boundaryProvider{
	answers: []boundaryAnswer{replyTo(`GET \S+/scenes/(\w+)( |$)`,
		`{"metadata":{"id":"$1","name":"Roadmap","collection":"outsideCollection"}}`)},
	cases: []boundaryCase{{name: "collection", targets: []string{"collection/boundaryAllowed", "scene/boundaryScene"},
		control: []string{"*"}, marks: []string{"boundary"}}}}

var boundaryLexware = &boundaryProvider{answers: []boundaryAnswer{replyTo(`GET \S+/v1/profile`,
	`{"organizationId":"11111111-2222-4333-8444-555555555555"}`)}, cases: []boundaryCase{{name: "organization",
	targets: []string{"organization/99999999-9999-4999-8999-999999999999"}}}}

// boundaryMatomo reads by POST; the first part of a method name says whether it reads.
var boundaryMatomo = &boundaryProvider{secrets: map[string]string{"password-confirmation": "synthetic-password"},
	reads: regexp.MustCompile(`method=\w+\.(get|is|has|check|validate)`),
	answers: []boundaryAnswer{replyTo(`method=API\.getMatomoVersion`, `{"value":"5.99.0"}`),
		replyTo(`method=API\.isPluginActivated`, `{"value":true}`),
		replyTo(`idSegment=(\d+)&method=SegmentEditor\.get`, `{"idsegment":$1,"name":"Other","definition":"countryCode==de",`+
			`"login":"example","enable_only_idsite":1}`),
		replyTo(`idReport=(\d+)&method=ScheduledReports\.getReports`, `[{"idreport":$1,"idsite":1,"login":"example",`+
			`"description":"Weekly","period":"week","type":"email","format":"html","reports":["VisitsSummary_get"]}]`)},
	prepare: func(serial int64, arguments map[string]any) {
		if _, ok := arguments["trustedHosts"]; ok {
			arguments["trustedHosts"] = []string{fmt.Sprintf(boundaryHost, serial)}
		}
	},
	cases: []boundaryCase{{name: "site", targets: []string{"site/880088"}, control: []string{"site", "instance"},
		marks: []string{"880088"}}}}

var nextcloudBoundaryTargets = []string{"folder/boundary", "calendar/boundary", "addressbook/boundary",
	"talk/boundary", "deck/990001", "notes/boundary"}

// davTrash answers the properties of one deleted entry.
func davTrash(path, properties string) boundaryAnswer {
	return boundaryAnswer{match: regexp.MustCompile(`PROPFIND \S+(/remote\.php/dav` + path + `)`),
		status: http.StatusMultiStatus, body: `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" ` +
			`xmlns:nc="http://nextcloud.org/ns" xmlns:c="http://nextcloud.com/ns"><d:response><d:href>$1</d:href>` +
			`<d:propstat><d:prop>` + properties + `</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat>` +
			`</d:response></d:multistatus>`}
}

var boundaryNextcloud = &boundaryProvider{secrets: map[string]string{"user-id": "someone"},
	answers: []boundaryAnswer{
		replyTo(`GET \S+/notes/(\d+)`, `{"id":$1,"title":"Other","category":"Elsewhere","etag":"e1","content":"x"}`),
		replyTo(`GET \S+/shares/(\d+)`, `{"ocs":{"meta":{"status":"ok","statuscode":200},"data":[{"id":"$1",`+
			`"uid_owner":"someone","share_type":0,"share_with":"bob","path":"/Elsewhere/plan.pdf",`+
			`"item_type":"file","permissions":1}]}}`),
		davTrash(`/trashbin/someone/trash/([^ ]+)`, `<d:resourcetype/><nc:trashbin-filename>plan.pdf`+
			`</nc:trashbin-filename><nc:trashbin-original-location>Elsewhere/plan.pdf</nc:trashbin-original-location>`),
		davTrash(`/calendars/someone/trashbin/objects/([^ ]+)`, `<d:resourcetype/><d:getcontenttype>`+
			`text/calendar; component=vevent</d:getcontenttype><c:deleted-at>2026-01-02T03:04:05+00:00</c:deleted-at>`+
			`<c:calendar-uri>elsewhere</c:calendar-uri>`),
	},
	fix: map[string]string{
		"nextcloud.shares.shares.update": `{"update":false}`,
		"nextcloud.files.files.create":   `{"content_base64":"eA=="}`,
		"nextcloud.files.files.update":   `{"content_base64":"eA=="}`,
	},
	cases: []boundaryCase{
		{name: "content", targets: nextcloudBoundaryTargets,
			control: []string{"folder", "calendar", "addressbook", "talk", "deck", "notes", "account"},
			marks:   []string{"boundary", "990001"}},
		{name: "admin", only: []string{"nextcloud.admin."}, targets: append([]string{"account"},
			nextcloudBoundaryTargets...), control: []string{"admin"}, marks: []string{"boundary", "990001"}},
	}}

var boundaryPenpot = &boundaryProvider{reads: regexp.MustCompile(`/command/get-`), answers: []boundaryAnswer{
	replyTo(`/command/get-projects \S+0001"`, `[{"id":"00000000-0000-0000-0000-000000000002","name":"Other",`+
		`"team-id":"00000000-0000-0000-0000-000000000001"}]`),
	replyTo(`/command/get-project-files `, `[{"id":"00000000-0000-0000-0000-000000000003","name":"Other",`+
		`"project-id":"00000000-0000-0000-0000-000000000002","revn":1}]`),
	replyTo(`/command/get-(projects|team-deleted-files) `, `[]`),
}, cases: []boundaryCase{{
	name: "team", targets: []string{"team/99999999-9999-4999-8999-999999999999"},
	control: []string{"team/00000000-0000-0000-0000-000000000001"}, marks: []string{"99999999-9999"}}}}

var boundarySeaTableAccount = &boundaryProvider{cases: []boundaryCase{{name: "base",
	targets: []string{"990001/boundary"}, control: []string{"1/Sales"}, marks: []string{"990001"}}}}

var boundarySeaTable = &boundaryProvider{
	answers: []boundaryAnswer{
		replyTo(`app-access-token`, `{"app_name":"boundary","access_token":"synthetic0base0token0000000000000000",`+
			`"dtable_uuid":"00000000-0000-4000-8000-000000000001","dtable_server":"https://cloud.seatable.io/api-gateway/",`+
			`"dtable_name":"Sales","workspace_id":1}`),
		replyTo(`GET \S+/metadata`, `{"metadata":{"tables":[{"_id":"0000","name":"Outside","columns":[{"key":"0000",`+
			`"name":"Name","type":"text"}],"views":[]},{"_id":"0001","name":"boundary","columns":[],"views":[]}]}}`),
	},
	fix: map[string]string{
		"seatable.base.rows.create": `{"values":{"Name":"Acme"}}`,
		"seatable.base.rows.update": `{"values":{"Name":"Acme"}}`,
	},
	cases: []boundaryCase{
		{name: "table", targets: []string{"boundary"}, control: []string{"*"}, marks: []string{"boundary"},
			set: map[string]any{"table": "Outside"}},
		{name: "base", targets: []string{"boundary"}, control: []string{"*"}, marks: []string{"boundary"},
			without: []string{"table"}},
	}}

var boundaryTodoist = &boundaryProvider{answers: []boundaryAnswer{
	replyTo(`GET \S+/(comments|reminders)/(\w+)( |$)`, `{"id":"$2","content":"x",`+
		`"item_id":"outsideTask","task_id":"outsideTask"}`),
	replyTo(`GET \S+/(tasks|sections)/(\w+)( |$)`, `{"id":"$2","content":"x","name":"Other",`+
		`"project_id":"outsideProject"}`),
	replyTo(`GET \S+/projects/(\w+)( |$)`, `{"id":"$1","name":"Other"}`),
}, cases: []boundaryCase{{name: "project",
	targets: []string{"boundaryAllowed", "section/boundarySection"}, control: []string{"*"},
	marks: []string{"boundary"}}}}

const boundaryUUID = `{"id":"11111111-2222-4333-8444-555555555555"}`

var boundaryTwenty = &boundaryProvider{
	fix: map[string]string{
		"twenty-crm.companies.delete":  boundaryUUID,
		"twenty-crm.companies.destroy": boundaryUUID,
		"twenty-crm.companies.restore": boundaryUUID,
		"twenty-crm.companies.update":  `{"id":"11111111-2222-4333-8444-555555555555","name":"Acme"}`,
	},
	cases: []boundaryCase{{name: "object", targets: []string{"object/boundary"}, marks: []string{"boundary"}}}}

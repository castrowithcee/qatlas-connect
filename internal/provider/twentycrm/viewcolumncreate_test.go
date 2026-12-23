package twentycrm

import (
	"net/http"
	"strings"
	"testing"
)

const (
	colGroup     = "77777777-0000-4000-8000-0000000000a1"
	colGroupGone = "77777777-0000-4000-8000-0000000000a2"
)

// serveGroupedColumns serves a view that holds one live and one deleted column group.
func serveGroupedColumns(t *testing.T, status int, answer string) *[]metaWriteCall {
	t.Helper()
	view := strings.TrimSuffix(colViewJSON(colView, "WORKSPACE", "TABLE", true, ""), "}") +
		`,"viewFieldGroups":[{"id":"` + colGroup + `"},{"id":"` + colGroupGone + `","deletedAt":"2026-01-01T00:00:00Z"}]}`
	reads := map[string]string{viewsPath + "/" + colView: view, metadataObjectsPath + "/" + metaObjID: colObjectJSON}
	return serveMetaWrite(t, reads, func() (*http.Response, error) { return jsonResponse(status, answer), nil })
}

func columnOptionArgs(extra string) string {
	return strings.TrimSuffix(createArgs(colOK), "}") + "," + extra + "}"
}

func TestViewColumnsCreateSendsEveryNewArgument(t *testing.T) {
	rule := `{"type":"VARIABLE","path":"currentUser"}`
	for name, test := range map[string]struct{ args, want string }{
		"aggregate": {`"aggregate_operation":"COUNT"`, `"aggregateOperation":"COUNT"`},
		"label":     {`"label":"Deal value"`, `"label":"Deal value"`},
		"group":     {`"view_field_group_id":"` + strings.ToUpper(colGroup) + `"`, `"viewFieldGroupId":"` + colGroup + `"`},
		"rule":      {`"conditional_availability":` + rule, `"conditionalAvailability":` + rule},
	} {
		t.Run(name, func(t *testing.T) {
			calls := serveGroupedColumns(t, http.StatusCreated, colWire(colNewID, colView, colOK, ""))
			if _, err := runMetaWrite(invokeViewFieldsCreate, columnOptionArgs(test.args)); err != nil {
				t.Fatal(err)
			}
			if sent := metaWrites(calls); len(sent) != 1 || !strings.Contains(sent[0].Body, test.want) {
				t.Errorf("writes = %+v, want %s", sent, test.want)
			}
		})
	}
}

func TestViewColumnsCreateRefusesBadNewArgumentsWithoutWriting(t *testing.T) {
	for name, args := range map[string]string{
		"aggregate":     `"aggregate_operation":"MEDIAN"`,
		"blank label":   `"label":" "`,
		"long label":    `"label":"` + strings.Repeat("x", 101) + `"`,
		"group id":      `"view_field_group_id":"x"`,
		"foreign group": `"view_field_group_id":"` + metaObjID + `"`,
		"deleted group": `"view_field_group_id":"` + colGroupGone + `"`,
		"rule":          `"conditional_availability":{"type":"OTHER"}`,
	} {
		t.Run(name, func(t *testing.T) {
			calls := serveGroupedColumns(t, http.StatusCreated, `{}`)
			_, err := runMetaWrite(invokeViewFieldsCreate, columnOptionArgs(args))
			if !asInvalidOK(err) || len(metaWrites(calls)) != 0 {
				t.Errorf("err = %v, writes = %+v", err, metaWrites(calls))
			}
		})
	}
}

func TestViewColumnsCreateNamesArgumentsAnOlderTwentyIgnored(t *testing.T) {
	for argument, test := range map[string]struct{ value, member string }{
		"label":                    {`"Value"`, "label"},
		"conditional_availability": {`{"type":"VARIABLE","path":"currentUser"}`, "conditionalAvailability"},
	} {
		for _, extra := range []string{"", `,"` + test.member + `":null`} {
			t.Run(argument, func(t *testing.T) {
				calls := serveGroupedColumns(t, http.StatusCreated, colWire(colNewID, colView, colOK, extra))
				out, err := runMetaWrite(invokeViewFieldsCreate, columnOptionArgs(`"`+argument+`":`+test.value))
				if err != nil || len(metaWrites(calls)) != 1 {
					t.Fatalf("err = %v, calls = %+v", err, *calls)
				}
				if strings.Contains(out, `"ignored":["`+argument+`"]`) == (extra != "") ||
					strings.Contains(out, "ignored") == (extra != "") {
					t.Errorf("answer extra %q: result = %s", extra, out)
				}
			})
		}
	}
}

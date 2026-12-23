package twentycrm

import (
	"strings"
	"testing"
)

const viewOptionBase = `"name":"Open deals","object_id":"` + metaObjID + `"`

func viewOptionArgs(kind, extra string) string {
	args := `{` + viewOptionBase + `,"type":"` + kind + `"`
	if kind == "KANBAN" {
		args += `,"main_group_by_field_id":"` + metaFieldID + `"`
	}
	return args + `,` + extra + `}`
}

func TestViewsCreateSendsEveryNewArgument(t *testing.T) {
	aggregate := `"kanban_aggregate_operation":"SUM","kanban_aggregate_operation_field_id":"` + vwText + `"`
	for name, test := range map[string]struct{ kind, args, want string }{
		"position":     {"TABLE", `"position":2.5`, `"position":2.5`},
		"compact":      {"TABLE", `"is_compact":true`, `"isCompact":true`},
		"empty groups": {"TABLE", `"should_hide_empty_groups":true`, `"shouldHideEmptyGroups":true`},
		"group tabs":   {"TABLE", `"should_display_groups_as_tabs":false`, `"shouldDisplayGroupsAsTabs":false`},
		"load limit":   {"TABLE", `"group_load_limit":20`, `"groupLoadLimit":20`},
		"count without field": {"KANBAN", `"kanban_aggregate_operation":"COUNT"`,
			`"kanbanAggregateOperation":"COUNT"`},
		"column width": {"KANBAN", `"kanban_column_width":200`, `"kanbanColumnWidth":200`},
		"operation":    {"KANBAN", aggregate, `"kanbanAggregateOperation":"SUM"`},
		"operation field": {"KANBAN", aggregate,
			`"kanbanAggregateOperationFieldMetadataId":"` + vwText + `"`},
		"pinned field": {"LIST", `"list_pinned_field_id":"` + vwText + `"`, `"listPinnedFieldMetadataId":"` + vwText + `"`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err, calls := vwCreate(t, viewOptionArgs(test.kind, test.args),
				vwView(vwNewView, "WORKSPACE", test.kind, "", true))
			if err != nil {
				t.Fatal(err)
			}
			if sent := metaWrites(calls); len(sent) != 1 || !strings.Contains(sent[0].Body, test.want) {
				t.Errorf("writes = %+v, want %s", sent, test.want)
			}
		})
	}
}

func TestViewsCreateWithoutNewArgumentsSendsTheSameBody(t *testing.T) {
	_, err, calls := vwCreate(t, `{`+viewOptionBase+`}`, vwView(vwNewView, "WORKSPACE", "TABLE", "", true))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"icon":"IconList","name":"Open deals","objectMetadataId":"` + metaObjID +
		`","type":"TABLE","visibility":"WORKSPACE"}`
	if sent := metaWrites(calls); len(sent) != 1 || sent[0].Body != want {
		t.Errorf("writes = %+v, want %s", sent, want)
	}
}

func TestViewsCreateRefusesBadNewArgumentsWithoutWriting(t *testing.T) {
	field := `"kanban_aggregate_operation_field_id":"` + vwText + `"`
	for name, args := range map[string]string{
		"negative position": viewOptionArgs("TABLE", `"position":-1`),
		"load limit":        viewOptionArgs("TABLE", `"group_load_limit":0`),
		"narrow column":     viewOptionArgs("KANBAN", `"kanban_column_width":149`),
		"wide column":       viewOptionArgs("KANBAN", `"kanban_column_width":401`),
		"width on table":    viewOptionArgs("TABLE", `"kanban_column_width":200`),
		"unknown operation": viewOptionArgs("KANBAN", `"kanban_aggregate_operation":"MEDIAN",`+field),
		"field alone":       viewOptionArgs("KANBAN", field),
		"pinned on table":   viewOptionArgs("TABLE", `"list_pinned_field_id":"`+vwText+`"`),
		"pinned not a uuid": viewOptionArgs("LIST", `"list_pinned_field_id":"x"`),
		"pinned unknown":    viewOptionArgs("LIST", `"list_pinned_field_id":"`+vwUnknownField+`"`),
		"pinned inactive":   viewOptionArgs("LIST", `"list_pinned_field_id":"`+vwOff+`"`),
		"aggregate unknown": viewOptionArgs("KANBAN", `"kanban_aggregate_operation":"SUM",`+
			`"kanban_aggregate_operation_field_id":"`+vwUnknownField+`"`),
	} {
		t.Run(name, func(t *testing.T) {
			_, err, calls := vwCreate(t, args, `{}`)
			if !asInvalidOK(err) || len(metaWrites(calls)) != 0 {
				t.Errorf("err = %v, writes = %+v", err, metaWrites(calls))
			}
		})
	}
}

func TestViewsUpdateRefusesCreateArguments(t *testing.T) {
	refuse(t)
	if _, err := runMetaWrite(invokeViewsUpdate, `{"id":"`+viewID+`","name":"a","is_compact":true}`); !asInvalidOK(err) {
		t.Errorf("err = %v, want invalid-request", err)
	}
}

func TestViewsCreateNamesArgumentsAnOlderTwentyIgnored(t *testing.T) {
	for argument, test := range map[string]struct{ kind, value, member string }{
		"should_display_groups_as_tabs": {"TABLE", `true`, "shouldDisplayGroupsAsTabs"},
		"group_load_limit":              {"TABLE", `25`, "groupLoadLimit"},
		"list_pinned_field_id":          {"LIST", `"` + vwText + `"`, "listPinnedFieldMetadataId"},
	} {
		for _, present := range []bool{false, true} {
			t.Run(argument, func(t *testing.T) {
				answer := vwView(vwNewView, "WORKSPACE", test.kind, "", true)
				if present {
					answer = strings.TrimSuffix(answer, "}") + `,"` + test.member + `":null}`
				}
				out, err, calls := vwCreate(t, viewOptionArgs(test.kind, `"`+argument+`":`+test.value), answer)
				if err != nil || len(metaWrites(calls)) != 1 {
					t.Fatalf("err = %v, calls = %+v", err, *calls)
				}
				if strings.Contains(out, `"ignored":["`+argument+`"]`) == present || strings.Contains(out, "ignored") == present {
					t.Errorf("present %v: result = %s", present, out)
				}
			})
		}
	}
}

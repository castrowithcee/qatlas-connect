package twentycrm

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const layoutRule = `{"type":"VARIABLE","path":"currentUser"}`

func ruleArgs(args, rule string) string {
	return strings.TrimSuffix(args, "}") + `,"conditional_availability":` + rule + "}"
}

func TestPageLayoutTabsCreateSendsTheVisibilityRule(t *testing.T) {
	calls := serveTabs(t, http.StatusCreated, tabWire(layoutID, "Tab", 1, ""))
	if _, err := runColumn(invokePageLayoutTabsCreate, ruleArgs(tabArgs(layoutID, "Tab", "1"), layoutRule)); err != nil {
		t.Fatal(err)
	}
	sent := columnWrites(calls)
	if len(sent) != 1 || !strings.Contains(sent[0].Body, `"conditionalAvailability":`+layoutRule) {
		t.Errorf("writes = %+v", sent)
	}
}

func TestPageLayoutWidgetsCreateSendsTheVisibilityRule(t *testing.T) {
	calls := serveWidgets(t, http.StatusCreated,
		widgetWire(wNewWidget, layoutTabID, "Notes", "STANDALONE_RICH_TEXT", "", wGrid))
	if _, err := runColumn(invokePageLayoutWidgetsCreate, ruleArgs(richArgs("x"), layoutRule)); err != nil {
		t.Fatal(err)
	}
	sent := columnWrites(calls)
	if len(sent) != 1 || !strings.Contains(sent[0].Body, `"conditionalAvailability":`+layoutRule) {
		t.Errorf("writes = %+v", sent)
	}
}

func TestPageLayoutCreateRefusesABadRuleBeforeAnyRequest(t *testing.T) {
	calls := serveTabs(t, http.StatusCreated, `{}`)
	_, tabErr := runColumn(invokePageLayoutTabsCreate, ruleArgs(tabArgs(layoutID, "Tab", "1"), `{"type":"OTHER"}`))
	_, widgetErr := runColumn(invokePageLayoutWidgetsCreate, ruleArgs(richArgs("x"), `null`))
	if !asInvalidOK(tabErr) || !asInvalidOK(widgetErr) || len(*calls) != 0 {
		t.Errorf("errs = %v, %v, calls = %+v", tabErr, widgetErr, *calls)
	}
}

func TestPageLayoutCreateNamesARuleAnOlderTwentyIgnored(t *testing.T) {
	present := `,"conditionalAvailability":null`
	for name, run := range map[string]func(extra string) (*[]colCall, any, error){
		"tab": func(extra string) (*[]colCall, any, error) {
			calls := serveTabs(t, http.StatusCreated, tabWire(layoutID, "Tab", 1, extra))
			out, err := runColumn(invokePageLayoutTabsCreate, ruleArgs(tabArgs(layoutID, "Tab", "1"), layoutRule))
			return calls, out, err
		},
		"widget": func(extra string) (*[]colCall, any, error) {
			wire := widgetWire(wNewWidget, layoutTabID, "Notes", "STANDALONE_RICH_TEXT", "", wGrid)
			calls := serveWidgets(t, http.StatusCreated, strings.TrimSuffix(wire, "}")+extra+"}")
			out, err := runColumn(invokePageLayoutWidgetsCreate, ruleArgs(richArgs("x"), layoutRule))
			return calls, out, err
		},
	} {
		for _, extra := range []string{"", present} {
			t.Run(name, func(t *testing.T) {
				calls, result, err := run(extra)
				if err != nil || len(columnWrites(calls)) != 1 {
					t.Fatalf("err = %v, calls = %+v", err, *calls)
				}
				out, _ := json.Marshal(result)
				if strings.Contains(string(out), `"ignored":["conditional_availability"]`) == (extra != "") ||
					strings.Contains(string(out), "ignored") == (extra != "") {
					t.Errorf("answer extra %q: result = %s", extra, out)
				}
			})
		}
	}
}

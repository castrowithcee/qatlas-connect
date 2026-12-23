package makeapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const ownTemplate int64 = 70

// createWithTemplate answers a template read with template and a create with a scenario of the bound team, and
// returns the bodies of the create requests.
func createWithTemplate(t *testing.T, calls *[]call, template string) (*environment, *[]map[string]any) {
	t.Helper()
	bodies := &[]map[string]any{}
	env := newEnvironment(t, calls, func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == fmt.Sprintf("%s/templates/%d", apiPath, ownTemplate):
			return jsonResponse(200, `{"template":`+template+`}`), nil
		case r.Method == http.MethodPost && r.URL.Path == apiPath+"/scenarios":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			*bodies = append(*bodies, body)
			return jsonResponse(200, `{"scenario":`+scenarioJSONOf(newScenario, ownTeam, "My scenario")+`}`), nil
		}
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		return nil, nil
	})
	return env, bodies
}

func TestScenariosCreateSendsTheTemplateAndTheInterface(t *testing.T) {
	const input, output, link = `[{"name":"a","type":"text"}]`, `[]`, `{"versionId":3}`
	cases := []struct {
		name, extra string
		requests    int
		want        string
	}{
		{"none", "", 1, `{}`},
		{"template", fmt.Sprintf(`"template_id":%d`, ownTemplate), 2, fmt.Sprintf(`{"basedon":%d}`, ownTemplate)},
		{"input", `"input_spec":` + input, 1, `{"metadata":{"input_spec":` + input + `}}`},
		{"output", `"output_spec":` + output, 1, `{"metadata":{"output_spec":` + output + `}}`},
		{"link", `"template_metadata":` + link, 1, `{"metadata":{"template_metadata":` + link + `}}`},
		{"all", fmt.Sprintf(`"template_id":%d,"input_spec":%s,"output_spec":%s,"template_metadata":%s`, ownTemplate,
			input, output, link), 2, fmt.Sprintf(`{"basedon":%d,"metadata":{"input_spec":%s,"output_spec":%s,`+
			`"template_metadata":%s}}`, ownTemplate, input, output, link)},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var calls []call
			env, bodies := createWithTemplate(t, &calls, fmt.Sprintf(`{"id":%d,"teamId":%d}`, ownTemplate, ownTeam))
			if _, err := env.confirmed(scenariosCreate.ID, "open", minimalCreateArguments(tt.extra)); err != nil {
				t.Fatal(err)
			}
			want := map[string]any{"teamId": float64(ownTeam), "scheduling": minimalScheduling,
				"blueprint": `{"name":"My scenario","flow":[]}`}
			if err := json.Unmarshal([]byte(tt.want), &want); err != nil {
				t.Fatal(err)
			}
			if len(calls) != tt.requests || len(*bodies) != 1 || !reflect.DeepEqual((*bodies)[0], want) {
				t.Fatalf("calls = %d, bodies = %v, want %d calls and %v", len(calls), *bodies, tt.requests, want)
			}
		})
	}
}

// The token may read templates of other teams, so only the bound team's own and public ones are accepted.
func TestScenariosCreateBindsTheTemplateToTheTeam(t *testing.T) {
	cases := []struct {
		name, template string
		created        int
	}{
		{"foreign", fmt.Sprintf(`{"id":%d,"teamId":%d,"public":false}`, ownTemplate, foreignTeam), 0},
		{"no team", fmt.Sprintf(`{"id":%d}`, ownTemplate), 0},
		{"another template", fmt.Sprintf(`{"id":%d,"teamId":%d}`, ownTemplate+1, ownTeam), 0},
		{"public", fmt.Sprintf(`{"id":%d,"teamId":%d,"public":true}`, ownTemplate, foreignTeam), 1},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var calls []call
			env, bodies := createWithTemplate(t, &calls, tt.template)
			_, err := env.confirmed(scenariosCreate.ID, "open",
				minimalCreateArguments(fmt.Sprintf(`"template_id":%d`, ownTemplate)))
			if (err == nil) != (tt.created == 1) || len(*bodies) != tt.created {
				t.Fatalf("err = %v, creates = %d, want %d", err, len(*bodies), tt.created)
			}
		})
	}
}

func TestScenariosCreateRefusesAnInvalidOriginLocally(t *testing.T) {
	deep := strings.Repeat(`{"a":`, maxInterfaceDepth+1) + "1" + strings.Repeat("}", maxInterfaceDepth+1)
	large := `{"a":"` + strings.Repeat("x", maxInterfaceBytes) + `"}`
	many := `[` + strings.TrimSuffix(strings.Repeat(`{},`, maxInterfaceFields+1), ",") + `]`
	for _, extra := range []string{`"template_id":0`, `"template_id":"1"`, `"input_spec":{}`, `"input_spec":["a"]`,
		`"input_spec":` + many, `"output_spec":[` + large + `]`, `"output_spec":"a"`, `"template_metadata":[]`,
		`"template_metadata":` + deep, `"template_metadata":` + large} {
		var calls []call
		env, _ := createWithTemplate(t, &calls, `{}`)
		_, err := env.confirmed(scenariosCreate.ID, "open", minimalCreateArguments(extra))
		if !isInvalidRequest(err) || len(calls) != 0 || *env.reads != 0 {
			t.Errorf("%.60s: err = %v, calls = %d, secret reads = %d, want a local refusal", extra, err, len(calls),
				*env.reads)
		}
	}
}

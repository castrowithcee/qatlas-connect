package forge

import (
	"net/http"
	"strings"
	"testing"
)

func TestWebhookTargetsAreShownMasked(t *testing.T) {
	for _, tc := range []struct{ address, host string }{
		{"https://hooks.slack.com/services/T1/B2/TOKEN", "hooks.slack.com"},
		{"https://h.example/p/TOKEN?k=V#f", "h.example"},
		{"https://TOKEN" + "@" + "h.example/hook?TOKEN", "h.example"},
	} {
		row := `{"id":4,"config":{"url":"` + tc.address + `"},"url":"` + tc.address + `"}`
		respond := func(c call) *http.Response {
			if strings.HasSuffix(c.path, "/hooks/4") {
				return jsonResponse(200, row)
			}
			return jsonResponse(200, `[`+row+`]`)
		}
		for _, p := range products {
			check := func(label string, result map[string]any, err error) {
				t.Helper()
				out := toJSON(t, result)
				if err != nil || !strings.Contains(out, `"url":"https://`) || !strings.Contains(out, tc.host) ||
					strings.Contains(out, "TOKEN") || strings.Contains(out, "T1") || strings.Contains(out, "B2") {
					t.Errorf("%s %s %s: %s, %v", p.id, label, tc.address, out, err)
				}
			}
			e := newAccessEnvironment(t, p, respond)
			result, err := e.invoke(t, webhooksList, "access-open", `{"repository":"acme/widget"}`)
			check("list", result, err)
			result, err = e.invoke(t, webhooksGet, "access-open", `{"repository":"acme/widget","hook_id":4}`)
			check("get", result, err)
			a := newAdminEnvironment(t, p, defaultVersion(p), respond)
			result, err = a.call(t, adminWebhooksList, "admin-open", `{}`, false)
			check("admin list", result, err)
			result, err = a.call(t, adminWebhooksGet, "admin-open", `{"hook_id":4}`, false)
			check("admin get", result, err)
		}
	}
}

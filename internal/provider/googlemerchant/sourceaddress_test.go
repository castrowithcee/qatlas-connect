package googlemerchant

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

func TestCallbackAndFetchAddressesAreMasked(t *testing.T) {
	// Joined from parts so that no scanner takes it for an e-mail address.
	userinfo := "https://" + "x-user" + "@" + "h.example/p"
	cases := []struct{ address, host string }{
		{"https://hooks.slack.com/services/T1/B2/TOKEN", "hooks.slack.com"},
		{"https://h.example/p/TOKEN?k=V#f", "h.example"},
		{userinfo, "h.example"},
		{"sftp://h.example/p/TOKEN", "[unreadable address]"},
	}
	subscriptionName := "accounts/7/notificationsubscriptions/" + subOne
	for _, c := range cases {
		row := `{"name":"` + subscriptionName + `","callBackUri":"` + c.address + `"}`
		source := `{"name":"accounts/1000001/dataSources/13","fileInput":{"fetchSettings":{"fetchUri":"` +
			c.address + `"}}}`
		calls := []struct {
			name, answer, args string
			handler            capability.Handler
		}{
			{"subscriptions.list", `{"notificationSubscriptions":[` + row + `]}`, `{"account":"7"}`,
				handleNotificationSubscriptionsList},
			{"subscriptions.get", row, `{"account":"7","subscription_id":"` + subOne + `"}`,
				handleNotificationSubscriptionsGet},
			{"data-sources.list", `{"dataSources":[` + source + `]}`, `{"account":"1000001"}`, handleDataSourcesList},
			{"data-sources.get", source, `{"account":"1000001","data_source":"13"}`, handleDataSourcesGet},
			{"data-sources.update", source, `{"account":"1000001","data_source":"13","display_name":"A"}`,
				handleDataSourcesUpdate},
		}
		for _, call := range calls {
			h := newHarness(t)
			h.google.api = func(*http.Request) (int, string, http.Header) { return 200, call.answer, nil }
			out, err := h.call(t, call.handler, call.args)
			if err != nil {
				t.Fatalf("%s: %v", call.name, err)
			}
			encoded, _ := json.Marshal(out)
			text := string(encoded)
			for _, secret := range []string{"TOKEN", "T1", "B2", "k=V", "#f", "x-user"} {
				if strings.Contains(text, secret) {
					t.Errorf("%s shows %q of %s: %s", call.name, secret, c.address, text)
				}
			}
			if !strings.Contains(text, c.host) {
				t.Errorf("%s lacks %q: %s", call.name, c.host, text)
			}
		}
	}
}

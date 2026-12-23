package aws

import (
	"encoding/json"
	"strings"
	"testing"
)

// Each member the update tools gained reaches the request, and a call without it sends what it always did.
func TestSESUpdateOptionalMembers(t *testing.T) {
	const contact = `"contact_list_name":"n","email_address":"a@example.com"`
	cases := []struct{ name, tool, args, want string }{
		{"delivery without mode", "configuration-set.put-delivery-options", `{"configuration_set_name":"s","tls_policy":"REQUIRE"}`,
			`{"TlsPolicy":"REQUIRE"}`},
		{"delivery mode", "configuration-set.put-delivery-options", `{"configuration_set_name":"s","shared_pool_delivery_mode":"ACCOUNT"}`,
			`{"SharedPoolDeliveryMode":"ACCOUNT"}`},
		{"list without schema", "contact-list.update", `{"contact_list_name":"n","description":"d"}`, `{"Description":"d"}`},
		{"schema and topic management", "contact-list.update",
			`{"contact_list_name":"n","topics":[{"topic_name":"t","display_name":"T","default_subscription_status":"OPT_IN","subscription_management":"DISABLED"}],"attributes_schema":{"signupDate":"DATE","address.city":"STRING"}}`,
			`{"Topics":[{"TopicName":"t","DisplayName":"T","DefaultSubscriptionStatus":"OPT_IN","SubscriptionManagement":"DISABLED"}],"AttributesSchema":{"signupDate":"DATE","address.city":"STRING"}}`},
		{"removed schema", "contact-list.update", `{"contact_list_name":"n","attributes_schema":{}}`, `{"AttributesSchema":{}}`},
		{"contact without status", "contact.update", `{` + contact + `,"unsubscribe_all":true}`, `{"UnsubscribeAll":true}`},
		{"contact status", "contact.update", `{` + contact + `,"default_subscription_status":"INHERIT"}`,
			`{"DefaultSubscriptionStatus":"INHERIT"}`},
	}
	for _, c := range cases {
		f := sesFake(func(sent) reply { return ok(`{}`) })
		e := sesEnv(t, f, "account/"+testAccount, "region/"+testRegion)
		if _, err := e.invokeConfirmed("aws.ses."+c.tool, c.args, true); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if calls := restCalls(f); len(calls) != 1 || !jsonEqual(calls[0].body, c.want) {
			t.Errorf("%s: calls = %+v", c.name, calls)
		}
	}
}

// Values the API does not accept end before any request.
func TestSESUpdateOptionalMemberRefusals(t *testing.T) {
	f := sesFake(func(sent) reply { return ok(`{}`) })
	e := sesEnv(t, f, "account/"+testAccount, "region/"+testRegion)
	for tool, args := range map[string][]string{
		"configuration-set.put-delivery-options": {`{"configuration_set_name":"s","shared_pool_delivery_mode":"LOCAL"}`},
		"contact-list.update": {
			`{"contact_list_name":"n","attributes_schema":{"a":"TEXT"}}`,
			`{"contact_list_name":"n","attributes_schema":{"ses:a":"STRING"}}`,
			`{"contact_list_name":"n","attributes_schema":{"a":"STRING","a.b":"STRING"}}`,
			`{"contact_list_name":"n","topics":[{"topic_name":"t","display_name":"T","default_subscription_status":"OPT_IN","subscription_management":"OFF"}]}`,
		},
		"contact.update": {`{"contact_list_name":"n","email_address":"a@example.com","default_subscription_status":"OPT_IN"}`},
	} {
		for _, a := range args {
			if _, err := e.invokeConfirmed("aws.ses."+tool, a, true); !isInvalidRequest(err) {
				t.Errorf("%s %s: %v", tool, a, err)
			}
		}
	}
	if len(f.requests) != 0 {
		t.Errorf("a refused call sent %v", f.actions())
	}
}

// The read tools return what the create and update tools set.
func TestSESReadsOptionalMembers(t *testing.T) {
	const destination = `"ImportDestination":{"ContactListDestination":{"ContactListName":"n","ContactListImportAction":"PUT",` +
		`"EmailAddressValidation":{"Status":"ENABLED","ConfidenceVerdictThreshold":"HIGH"}}}`
	const validation = `"email_address_validation":{"confidence_verdict_threshold":"HIGH","status":"ENABLED"}`
	for _, c := range []struct {
		tool, args, body string
		want             []string
	}{
		{"configuration-set.get", `{"configuration_set_name":"s"}`,
			`{"ConfigurationSetName":"s","TrackingOptions":{"MessageThreading":{"Status":"ENABLED","ReplyRuleSetArn":"` + sesRuleSetARN + `"}},` +
				`"DeliveryOptions":{"SharedPoolDeliveryMode":"REGIONAL"},"ContactListOptions":{"ListManagementOptions":{"ContactListName":"n","TopicName":"t"}}}`,
			[]string{`"message_threading":{`, `"reply_rule_set_arn":"` + sesRuleSetARN + `"`, `"shared_pool_delivery_mode":"REGIONAL"`,
				`"list_management_options":{`, `"topic_name":"t"`}},
		{"configuration-set.get", `{"configuration_set_name":"s"}`, `{"ContactListOptions":{"NoContactListOptions":{}}}`,
			[]string{`"region"`}},
		{"contact-list.get", `{"contact_list_name":"n"}`,
			`{"ContactListName":"n","Topics":[{"TopicName":"t","SubscriptionManagement":"DISABLED"}],` +
				`"AttributesSchemaDetails":{"signupDate":{"Type":"DATE","Status":"PENDING"}}}`,
			[]string{`"subscription_management":"DISABLED"`, `"signupDate":{`, `"status":"PENDING"`, `"type":"DATE"`}},
		{"contact.get", `{"contact_list_name":"n","email_address":"a@example.com"}`, `{"DefaultSubscriptionStatus":"OPT_OUT"}`,
			[]string{`"default_subscription_status":"OPT_OUT"`}},
		{"contact.list", `{"contact_list_name":"n"}`, `{"Contacts":[{"EmailAddress":"a@example.com","DefaultSubscriptionStatus":"INHERIT"}]}`,
			[]string{`"default_subscription_status":"INHERIT"`}},
		{"import-job.get", `{"job_id":"j"}`, `{"JobId":"j",` + destination + `}`, []string{validation}},
		{"import-job.list", `{}`, `{"ImportJobs":[{"JobId":"j",` + destination + `}]}`, []string{validation}},
	} {
		f := sesFake(func(sent) reply { return ok(c.body) })
		e := sesEnv(t, f, "account/"+testAccount, "region/"+testRegion)
		text, err := e.invoke("aws.ses."+c.tool, c.args)
		if err != nil || !json.Valid([]byte(text)) {
			t.Errorf("%s: %v %s", c.tool, err, text)
			continue
		}
		if strings.Contains(c.body, "NoContactListOptions") && strings.Contains(text, "contact_list") {
			t.Errorf("%s: a set without a list names one: %s", c.tool, text)
		}
		for _, part := range c.want {
			if !strings.Contains(text, part) {
				t.Errorf("%s: %s lacks %s", c.tool, text, part)
			}
		}
	}
}

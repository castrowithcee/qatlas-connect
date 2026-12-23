package aws

import (
	"strings"
	"testing"
)

const (
	sesRuleSet    = ":mailmanager-rule-set/rs-0123456789abcdefghijklmn"
	sesRuleSetARN = "arn:aws:ses:" + testRegion + ":" + testAccount + sesRuleSet
)

// Each optional member of the create tools reaches the request, and a call without it sends what it always did.
func TestSESCreateOptionalMembers(t *testing.T) {
	const s3 = `"import_data_source":{"s3_url":"s3://my-bucket/a.csv","data_format":"CSV"}`
	const wantS3 = `"ImportDataSource":{"S3Url":"s3://my-bucket/a.csv","DataFormat":"CSV"}`
	cases := []struct{ name, tool, args, want string }{
		{"set without options", "configuration-set.create", `{"configuration_set_name":"s"}`, `{"ConfigurationSetName":"s"}`},
		{"contact list management", "configuration-set.create",
			`{"configuration_set_name":"s","contact_list_options":{"list_management_options":{"contact_list_name":"news","topic_name":"weekly"}}}`,
			`{"ConfigurationSetName":"s","ContactListOptions":{"ListManagementOptions":{"ContactListName":"news","TopicName":"weekly"}}}`},
		{"no contact list", "configuration-set.create", `{"configuration_set_name":"s","contact_list_options":{"no_contact_list_options":{}}}`,
			`{"ConfigurationSetName":"s","ContactListOptions":{"NoContactListOptions":{}}}`},
		{"message threading without a domain", "configuration-set.create",
			`{"configuration_set_name":"s","tracking_options":{"message_threading":{"status":"ENABLED","reply_to_local_part_prefix":"support","reply_to_display_name":"Support","reply_rule_set_arn":"` + sesRuleSetARN + `"}}}`,
			`{"ConfigurationSetName":"s","TrackingOptions":{"MessageThreading":{"Status":"ENABLED","ReplyToLocalPartPrefix":"support","ReplyToDisplayName":"Support","ReplyRuleSetArn":"` + sesRuleSetARN + `"}}}`},
		{"disabled threading", "configuration-set.create", `{"configuration_set_name":"s","tracking_options":{"message_threading":{"status":"DISABLED"}}}`,
			`{"ConfigurationSetName":"s","TrackingOptions":{"MessageThreading":{"Status":"DISABLED"}}}`},
		{"shared pool", "configuration-set.create", `{"configuration_set_name":"s","delivery_options":{"shared_pool_delivery_mode":"REGIONAL"}}`,
			`{"ConfigurationSetName":"s","DeliveryOptions":{"SharedPoolDeliveryMode":"REGIONAL"}}`},
		{"list without options", "contact-list.create", `{"contact_list_name":"n"}`, `{"ContactListName":"n"}`},
		{"attributes and topic management", "contact-list.create",
			`{"contact_list_name":"n","topics":[{"topic_name":"t","display_name":"T","default_subscription_status":"OPT_IN","subscription_management":"DISABLED"}],"attributes_schema":{"signupDate":"DATE","address.city":"STRING"}}`,
			`{"ContactListName":"n","Topics":[{"TopicName":"t","DisplayName":"T","DefaultSubscriptionStatus":"OPT_IN","SubscriptionManagement":"DISABLED"}],"AttributesSchema":{"signupDate":"DATE","address.city":"STRING"}}`},
		{"contact without options", "contact.create", `{"contact_list_name":"n","email_address":"a@example.com"}`, `{"EmailAddress":"a@example.com"}`},
		{"contact opted out", "contact.create", `{"contact_list_name":"n","email_address":"a@example.com","default_subscription_status":"OPT_OUT"}`,
			`{"EmailAddress":"a@example.com","DefaultSubscriptionStatus":"OPT_OUT"}`},
		{"import without validation", "import-job.create",
			`{"import_destination":{"contact_list_destination":{"contact_list_name":"n","contact_list_import_action":"DELETE"}},` + s3 + `}`,
			`{"ImportDestination":{"ContactListDestination":{"ContactListName":"n","ContactListImportAction":"DELETE"}},` + wantS3 + `}`},
		{"import with validation", "import-job.create",
			`{"import_destination":{"contact_list_destination":{"contact_list_name":"n","contact_list_import_action":"PUT","email_address_validation":{"status":"ENABLED","confidence_verdict_threshold":"HIGH"}}},` + s3 + `}`,
			`{"ImportDestination":{"ContactListDestination":{"ContactListName":"n","ContactListImportAction":"PUT","EmailAddressValidation":{"Status":"ENABLED","ConfidenceVerdictThreshold":"HIGH"}}},` + wantS3 + `}`},
	}
	for _, c := range cases {
		f := direct(func(r sent, _ int) reply {
			if r.method == "HEAD" {
				return reply{status: 200}
			}
			return ok(`{}`)
		})
		e := sesEnv(t, f, "account/"+testAccount, "region/"+testRegion)
		if _, err := e.invokeConfirmed("aws.ses."+c.tool, c.args, true); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if _, calls := jobCalls(f); len(calls) != 1 || !jsonEqual(calls[0].body, c.want) {
			t.Errorf("%s: calls = %+v", c.name, calls)
		}
	}
}

// Values the API does not accept end before any request.
func TestSESCreateOptionalMemberRefusals(t *testing.T) {
	set := func(member string) string { return `{"configuration_set_name":"s",` + member + `}` }
	threading := func(body string) string { return set(`"tracking_options":{"message_threading":{` + body + `}}`) }
	rule := func(arn string) string { return threading(`"status":"ENABLED","reply_rule_set_arn":"` + arn + `"`) }
	schema := func(body string) string { return `{"contact_list_name":"n","attributes_schema":{` + body + `}}` }
	many := make([]string, 21)
	for i := range many {
		many[i] = `"a` + strings.Repeat("b", i) + `":"STRING"`
	}
	cases := map[string][]string{
		"configuration-set.create": {
			set(`"tracking_options":{"https_policy":"REQUIRE"}`),
			set(`"delivery_options":{"shared_pool_delivery_mode":"LOCAL"}`),
			set(`"contact_list_options":{}`),
			set(`"contact_list_options":{"no_contact_list_options":{},"list_management_options":{"contact_list_name":"n"}}`),
			set(`"contact_list_options":{"list_management_options":{"topic_name":"t"}}`),
			threading(``),
			threading(`"status":"ENABLED"`),
			threading(`"status":"DISABLED","reply_to_local_part_prefix":"-a"`),
			threading(`"status":"DISABLED","reply_to_display_name":"a\"b"`),
			rule("arn:aws:ses:" + testRegion + ":210987654321" + sesRuleSet),
			rule("arn:aws:ses:us-east-1:" + testAccount + sesRuleSet),
			rule(sesArchiveARN),
		},
		"contact-list.create": {
			schema(`"a":"TEXT"`), schema(`"":"STRING"`), schema(`"*":"STRING"`), schema(`"ses:a":"STRING"`), schema(`"a b":"STRING"`),
			schema(`"a$":"STRING"`), schema(`"a..b":"STRING"`), schema(`"a.b.c.d.e.f":"STRING"`), schema(`"a[0]":"STRING"`),
			schema(`"` + strings.Repeat("a", 65) + `":"STRING"`), schema(`"a":"STRING","a.b":"STRING"`), schema(strings.Join(many, ",")),
			`{"contact_list_name":"n","topics":[{"topic_name":"t","display_name":"T","default_subscription_status":"OPT_IN","subscription_management":"OFF"}]}`,
		},
		"contact.create": {`{"contact_list_name":"n","email_address":"a@example.com","default_subscription_status":"OPT_IN"}`},
		"import-job.create": {
			`{"import_destination":{"contact_list_destination":{"contact_list_name":"n","contact_list_import_action":"DELETE","email_address_validation":{"status":"ENABLED"}}},"import_data_source":{"s3_url":"s3://my-bucket/a.csv","data_format":"CSV"}}`,
			`{"import_destination":{"contact_list_destination":{"contact_list_name":"n","contact_list_import_action":"PUT","email_address_validation":{}}},"import_data_source":{"s3_url":"s3://my-bucket/a.csv","data_format":"CSV"}}`,
		},
	}
	f := sesFake(func(sent) reply { return ok(`{}`) })
	e := sesEnv(t, f, "account/"+testAccount, "region/"+testRegion, "region/us-east-1")
	for tool, list := range cases {
		for _, args := range list {
			if _, err := e.invokeConfirmed("aws.ses."+tool, args, true); !isInvalidRequest(err) {
				t.Errorf("%s %.200s: %v", tool, args, err)
			}
		}
	}
	if len(f.requests) != 0 {
		t.Errorf("a refused call sent %v", f.actions())
	}
}

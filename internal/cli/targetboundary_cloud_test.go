package cli

import (
	"fmt"
	"regexp"
	"strings"
)

// boundaryAWS binds account and region. Which account a call reaches follows from the credential alone, so
// the caller identity names the outside account.
var boundaryAWS = &boundaryProvider{
	secrets: map[string]string{"access_key_id": "AKIA000000000000",
		"secret_access_key": "synthetic/secret/000000000000000000000000"},
	reads: regexp.MustCompile(`Action=(Get|List)`),
	answers: []boundaryAnswer{replyTo(`Action=GetCallerIdentity`,
		`<GetCallerIdentityResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><GetCallerIdentityResult>`+
			`<UserId>x</UserId><Account>123456789012</Account><Arn>arn:aws:iam::123456789012:user/boundary</Arn>`+
			`</GetCallerIdentityResult></GetCallerIdentityResponse>`)},
	fix: map[string]string{
		"aws.s3.multipart-upload.upload-part":             `{"offset":0,"length":8}`,
		"aws.ses.deliverability-test-report.create":       `{"from_email_address":"sender@example.com"}`,
		"aws.ses.email-identity-certificate.disassociate": `{"email_identity":"example.com"}`,
		"aws.ses.email.send": `{"from_email_address":"sender@example.com",` +
			`"destination":{"to_addresses":["recipient@example.com"]}}`,
		"aws.ses.email.send-bulk": `{"from_email_address":"sender@example.com",` +
			`"bulk_email_entries":[{"destination":{"to_addresses":["recipient@example.com"]}}]}`,
		"aws.ses.multi-region-endpoint.create": `{"details":{"routes_details":[{"region":"us-east-1"}]}}`,
	},
	cases: []boundaryCase{
		{name: "account", targets: []string{"account/999988887777", "region/eu-central-1", "region/us-east-1"},
			control: []string{"account/123456789012", "region/eu-central-1", "region/us-east-1"},
			fill:    map[string]any{"region": "eu-central-1"}},
		{name: "region", targets: []string{"account/123456789012", "region/eu-north-1"},
			control: []string{"account/123456789012", "region/eu-central-1", "region/us-east-1"},
			marks:   []string{"eu-north-1"}, outside: []string{"eu-central-1"},
			set: map[string]any{"region": "eu-central-1"}},
	},
}

const boundaryClientWord = "synthetic-client-word"

var googleBoundarySecrets = map[string]string{"client_id": "synthetic-client-000000",
	"client_secret": boundaryClientWord, "refresh_token": "synthetic-refresh"}

var boundaryAds = &boundaryProvider{secrets: googleBoundarySecrets, reads: regexp.MustCompile(`:search`),
	cases: []boundaryCase{
		{name: "customer", targets: []string{"customers/9900000001"}, marks: []string{"9900000001"},
			outside: []string{"1234567890"}},
		{name: "manager", targets: []string{"managers/9900000002"}, marks: []string{"9900000002"},
			outside: []string{"1234567890"}},
	}}

var boundaryAnalytics = &boundaryProvider{secrets: googleBoundarySecrets, answers: []boundaryAnswer{
	replyTo(`GET \S+/(properties/\d+)( |$)`, `{"name":"$1","parent":"accounts/100","account":"accounts/100",`+
		`"displayName":"Other","propertyType":"PROPERTY_TYPE_ORDINARY"}`),
}, cases: []boundaryCase{
	{name: "property", targets: []string{"properties/990001"}, marks: []string{"990001"},
		skip:    []string{"google.analytics.accounts.delete"},
		outside: []string{"properties/200", "accounts/100"}},
	{name: "account", targets: []string{"accounts/990002"}, marks: []string{"990002"},
		skip:    []string{"google.analytics.accounts.delete"},
		outside: []string{"properties/200", "accounts/100"}},
	{name: "account itself", only: []string{"google.analytics.accounts."}, targets: []string{"accounts/990002"},
		control: []string{"accounts/100"}, marks: []string{"990002"}, outside: []string{"accounts/100"}},
}}

// boundaryBusinessProfile gives every plan resources of its own, since the provider spaces the changes of one
// account or location by seconds.
var boundaryBusinessProfile = &boundaryProvider{secrets: googleBoundarySecrets,
	prepare: func(serial int64, arguments map[string]any) {
		walkStrings(arguments, func(_, value string) string {
			value = strings.ReplaceAll(value, "accounts/1000001", fmt.Sprintf("accounts/1%06d", serial))
			return strings.ReplaceAll(value, "locations/2000002", fmt.Sprintf("locations/2%06d", serial))
		})
	},
	cases: []boundaryCase{
		{name: "account", targets: []string{"accounts/990001"}, marks: []string{"990001"}},
		{name: "location", targets: []string{"locations/990002"}, marks: []string{"990002"}},
	}}

var boundaryGoogleCloud = &boundaryProvider{secrets: googleBoundarySecrets,
	reads: regexp.MustCompile(`:(getIamPolicy|search|testIamPermissions)`),
	answers: []boundaryAnswer{
		replyTo(`GET \S+/v3/projects/([^/? ]+)( |$)`, `{"name":"projects/415104041262","projectId":"$1",`+
			`"parent":"folders/2001","displayName":"Old","state":"ACTIVE","etag":"e"}`),
		replyTo(`GET \S+/v3/folders/(\d+)( |$)`, `{"name":"folders/$1","parent":"organizations/9",`+
			`"displayName":"Team","state":"ACTIVE","etag":"e"}`),
		replyTo(`GET \S+/b/([\w-]+)\?fields=name`, `{"name":"$1","projectNumber":"415104041262"}`),
		replyTo(`GET \S+/hmacKeys/([^/? ]+)`, `{"accessId":"$1","projectId":"my-project-123","state":"INACTIVE",`+
			`"etag":"e","serviceAccountEmail":"backup"}`),
	},
	cases: []boundaryCase{
		{name: "resource", targets: []string{"projects/boundary-allowed", "folders/990002", "organizations/990003",
			"billingAccounts/0A0A0A-0B0B0B-0C0C0C"}, marks: []string{"boundary-allowed", "990002", "990003", "0A0A0A"},
			skip: []string{"google.cloud.folders.create", "google.cloud.folders.move"}},
		{name: "parent", only: []string{"google.cloud.folders.", "google.cloud.projects."},
			targets: []string{"projects/boundary-allowed", "folders/990002", "organizations/990003"},
			control: []string{"organizations/9", "folders/2001", "folders/2002", "projects/my-project-123"},
			marks:   []string{"boundary-allowed", "990002", "990003"}},
	}}

var boundaryMerchant = &boundaryProvider{secrets: googleBoundarySecrets, cases: []boundaryCase{
	{name: "account", targets: []string{"accounts/990001"}, marks: []string{"990001"}},
	{name: "advanced account", targets: []string{"advanced-accounts/990002"}, marks: []string{"990002"}},
}}

var boundaryRoute = &boundaryProvider{secrets: googleBoundarySecrets, cases: []boundaryCase{
	{name: "project", targets: []string{"projects/boundary-allowed"}, marks: []string{"boundary-allowed"}},
}}

var boundarySearchConsole = &boundaryProvider{secrets: googleBoundarySecrets, cases: []boundaryCase{
	{name: "property", targets: []string{"sc-domain:boundary.example.org"}, marks: []string{"boundary.example.org"}},
}}

var boundaryTagManager = &boundaryProvider{secrets: googleBoundarySecrets, cases: []boundaryCase{
	{name: "account", targets: []string{"accounts/990001"}, marks: []string{"990001"}},
	{name: "container", targets: []string{"accounts/1000001/containers/990002"}, marks: []string{"990002"}},
}}

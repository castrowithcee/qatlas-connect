package aws

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/aws/sigv4"
)

func init() {
	registerGuard("acm-certificate-arn", checkACMCertificateARN)
	registerGuard("ses-multi-region", checkSESMultiRegion)
	registerGuard("ses-reputation-policy-arn", checkSESReputationPolicyARN)
	registerGuard("ses-configuration-set-values", checkSESConfigurationSetValues)
	registerGuard("ses-tracking-domain", checkSESTrackingDomain)
}

// checkSESTrackingDomain keeps the redirect domain of tracking options mandatory, except with message
// threading, for which the API makes it optional.
func checkSESTrackingDomain(_ binding, _ string, args map[string]any) error {
	if options, ok := args["tracking_options"].(map[string]any); ok {
		_, threading := options["message_threading"]
		if _, ok := options["custom_redirect_domain"]; !ok && !threading {
			return &provider.InvalidRequestError{Message: "tracking_options.custom_redirect_domain is required"}
		}
	}
	return nil
}

// The SES tools work on sender identities of the bound account. The checks here run before any I/O, and the
// DNS help is derived by the tool from checked values, never copied from an answer.

var (
	dnsLabel       = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?$`)
	addressLocal   = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,64}$`)
	dkimToken      = regexp.MustCompile(`^[a-z0-9]{20,64}$`)
	regionNameForm = regexp.MustCompile(`^[a-z]{2}-[a-z]+-[0-9]{1,2}$`)
	// configSetName is the form SES documents for a configuration set name; the model gives no pattern.
	configSetName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	archiveID     = regexp.MustCompile(`^mailmanager-archive/a-[a-z0-9]{24,62}$`)
)

// validDomain reports a domain name of at least two labels, each of letters, digits, and inner hyphens, whose
// last label is not all digits.
func validDomain(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	labels := strings.Split(s, ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if len(l) > 63 || !dnsLabel.MatchString(l) {
			return false
		}
	}
	return strings.Trim(labels[len(labels)-1], "0123456789") != ""
}

// validIdentity reports an SES identity name: a domain, or an email address of a domain.
func validIdentity(s string) bool {
	if local, domain, isAddress := strings.Cut(s, "@"); isAddress {
		return len(s) <= 254 && addressLocal.MatchString(local) && validDomain(domain)
	}
	return validDomain(s)
}

func checkSESIdentity(_ binding, _ bool, name, value string) error {
	if !validIdentity(value) {
		return &provider.InvalidRequestError{Message: name + " must be a domain name or an email address"}
	}
	return nil
}

// checkSESIdentityARN accepts the ARN of an identity or of a configuration set in the bound account and an
// allowed region; the tag tools take either.
func checkSESIdentityARN(b binding, global bool, name, value string) error {
	if err := checkARNRegion(b, global, name, value); err != nil {
		return err
	}
	parts := strings.SplitN(value, ":", 6)
	if parts[2] == "ses" {
		if resource, ok := strings.CutPrefix(parts[5], "identity/"); ok && validIdentity(resource) {
			return nil
		}
		if resource, ok := strings.CutPrefix(parts[5], "configuration-set/"); ok && configSetName.MatchString(resource) {
			return nil
		}
	}
	return &provider.InvalidRequestError{Message: name + " must be the ARN of an SES identity or configuration set"}
}

func checkSESConfigurationSet(_ binding, _ bool, name, value string) error {
	if !configSetName.MatchString(value) {
		return &provider.InvalidRequestError{Message: name + " must be 1 to 64 letters, digits, underscores, or hyphens"}
	}
	return nil
}

// checkSESResourceARN accepts the ARN of an identity, a configuration set, or an email template in the bound
// account and an allowed region: the resources a tenant can hold and a reputation entity refers to.
func checkSESResourceARN(b binding, global bool, name, value string) error {
	if err := checkARNRegion(b, global, name, value); err != nil {
		return err
	}
	parts := strings.SplitN(value, ":", 6)
	if parts[2] == "ses" {
		if resource, ok := strings.CutPrefix(parts[5], "identity/"); ok && validIdentity(resource) {
			return nil
		}
		if resource, ok := strings.CutPrefix(parts[5], "configuration-set/"); ok && configSetName.MatchString(resource) {
			return nil
		}
		if checkSESTemplateARN(b, name, value) == nil {
			return nil
		}
	}
	return &provider.InvalidRequestError{Message: name + " must be the ARN of an SES identity, configuration set, or email template"}
}

// tenantARNResource is the resource part of a tenant ARN: the name and, as SES returns it, the ID.
var tenantARNResource = regexp.MustCompile(`^tenant/[A-Za-z0-9_-]{1,64}(/[A-Za-z0-9_-]{1,128})?$`)

// checkSESReputationEntityARN accepts what a reputation entity refers to: a tenant, or an identity, a
// configuration set, or a template, in the bound account and an allowed region.
func checkSESReputationEntityARN(b binding, global bool, name, value string) error {
	if err := checkARNRegion(b, global, name, value); err != nil {
		return err
	}
	if parts := strings.SplitN(value, ":", 6); parts[2] == "ses" && tenantARNResource.MatchString(parts[5]) {
		return nil
	}
	if checkSESResourceARN(b, global, name, value) != nil {
		return &provider.InvalidRequestError{Message: name + " must be the ARN of an SES tenant, identity, configuration set, or email template"}
	}
	return nil
}

// reputationPolicies are the policies SES manages; a customer has none of their own.
var reputationPolicies = []string{"none", "standard", "strict"}

// checkSESReputationPolicyARN accepts exactly an SES-managed reputation policy of an allowed region: the
// account segment is "aws", so no ARN of any account, the bound one included, passes.
func checkSESReputationPolicyARN(b binding, _ string, args map[string]any) error {
	value, _ := args["reputation_entity_policy"].(string)
	parts := strings.SplitN(value, ":", 6)
	if len(parts) == 6 && parts[0] == "arn" && parts[1] == "aws" && parts[2] == "ses" && slices.Contains(b.regions, parts[3]) &&
		parts[4] == "aws" && strings.HasPrefix(parts[5], "reputation-policy/") &&
		slices.Contains(reputationPolicies, strings.TrimPrefix(parts[5], "reputation-policy/")) {
		return nil
	}
	return &provider.InvalidRequestError{Message: "reputation_entity_policy must be arn:aws:ses:REGION:aws:reputation-policy/none, standard, or strict with a region this connection allows"}
}

// checkACMCertificateARN accepts only the ARN of an ACM certificate in the bound account and an allowed region.
func checkACMCertificateARN(b binding, _ string, args map[string]any) error {
	value, _ := args["certificate_arn"].(string)
	parts := strings.SplitN(value, ":", 6)
	resource, isCert := "", false
	if len(parts) == 6 {
		resource, isCert = strings.CutPrefix(parts[5], "certificate/")
	}
	if len(parts) != 6 || parts[0] != "arn" || parts[1] != "aws" || parts[2] != "acm" || !slices.Contains(b.regions, parts[3]) ||
		parts[4] != b.account || !isCert || resource == "" {
		return &provider.InvalidRequestError{Message: "certificate_arn must be the ARN of an ACM certificate in the account this connection is bound to and a region it allows"}
	}
	return nil
}

// checkSESMultiRegion accepts a multi-region endpoint only when every region it spans is one the connection
// allows: the region of the call and each region named in the routes. A route is not judged by a string form,
// since an unknown name is refused by SES and a known one must be in the allowlist all the same.
func checkSESMultiRegion(b binding, region string, args map[string]any) error {
	if !slices.Contains(b.regions, region) {
		return &provider.InvalidRequestError{Message: "the region of the call must be a region the connection allows"}
	}
	details, _ := args["details"].(map[string]any)
	routes, _ := details["routes_details"].([]any)
	if len(routes) == 0 {
		return &provider.InvalidRequestError{Message: "details.routes_details must name the secondary region"}
	}
	for _, r := range routes {
		route, _ := r.(map[string]any)
		if name, _ := route["region"].(string); !slices.Contains(b.regions, name) {
			return &provider.InvalidRequestError{Message: "every region in details.routes_details must be a region the connection allows"}
		}
	}
	return nil
}

// checkSESArchiveARN accepts only the ARN of a mail archive in the bound account and an allowed region.
func checkSESArchiveARN(b binding, name, value string) error {
	if err := checkARNRegion(b, false, name, value); err != nil {
		return err
	}
	parts := strings.SplitN(value, ":", 6)
	if parts[2] != "ses" || !archiveID.MatchString(parts[5]) {
		return &provider.InvalidRequestError{Message: name + " must be the ARN of an SES mail archive"}
	}
	return nil
}

// checkSESConfigurationSetValues judges the values of the configuration set options that name something
// outside the set, at the top level of a Put tool and nested in the options of create: the archive ARN
// and the custom redirect domain.
func checkSESConfigurationSetValues(b binding, _ string, args map[string]any) error {
	nested := func(group string) map[string]any {
		m, _ := args[group].(map[string]any)
		return m
	}
	for _, c := range []struct {
		scope map[string]any
		path  string
		key   string
		arn   bool
	}{
		{args, "archive_arn", "archive_arn", true},
		{nested("archiving_options"), "archiving_options.archive_arn", "archive_arn", true},
		{args, "custom_redirect_domain", "custom_redirect_domain", false},
		{nested("tracking_options"), "tracking_options.custom_redirect_domain", "custom_redirect_domain", false},
	} {
		value, set := c.scope[c.key]
		if !set {
			continue
		}
		text, _ := value.(string)
		if c.arn {
			if err := checkSESArchiveARN(b, c.path, text); err != nil {
				return err
			}
		} else if !validDomain(text) {
			return &provider.InvalidRequestError{Message: c.path + " must be a domain name"}
		}
	}
	return nil
}

// resultHook adds a member to the result of a tool from its arguments and its checked answer. A hook may read
// with the credentials that passed the account check; creds is empty for the tool that is the account check.
type resultHook func(ctx context.Context, c *Client, s toolSpec, creds sigv4.Credentials, result map[string]any, region string, args map[string]any)

// resultHooks are the hand-written result steps, by the name a curation table gives them.
var resultHooks = map[string]resultHook{
	"dns-records": func(_ context.Context, _ *Client, _ toolSpec, _ sigv4.Credentials, result map[string]any, region string, args map[string]any) {
		addDNSRecords(result, region, args)
	},
	"bucket-policy-status": addBucketPolicyStatus,
	"region-allowlist":     addRegionAllowlist,
}

// dkimZone matches the narrow form of an SES DKIM hosted zone: dkim.amazonses.com or
// dkim.<region-like label>.amazonses.com. SES names the zone per region and identity, so it is taken from the
// answer, but only in this form.
var dkimZone = regexp.MustCompile(`^dkim(\.[a-z0-9]+(-[a-z0-9]+)*)?\.amazonses\.com$`)

// maxDKIMTokens bounds the DKIM records of the help; SES issues three.
const maxDKIMTokens = 8

// addDNSRecords sets dns_records from the identity name the caller gave and the answer, taking from the
// answer only values of the expected form: a DKIM token of lowercase letters and digits, the DKIM signing
// hosted zone (without a valid one there are no DKIM records), and a MAIL FROM
// domain that is a subdomain of the identity. Anything else is left out of the help. An email address needs
// no records of its own.
func addDNSRecords(result map[string]any, region string, args map[string]any) {
	records := []any{}
	defer func() { result["dns_records"] = records }()
	identity, _ := args["email_identity"].(string)
	identity = strings.ToLower(identity)
	if !validDomain(identity) {
		return
	}
	add := func(purpose, kind, name, value string) {
		records = append(records, map[string]any{"purpose": purpose, "type": kind, "name": name, "value": value})
	}
	if dkim, ok := result["dkim_attributes"].(map[string]any); ok {
		tokens, _ := dkim["tokens"].([]any)
		zone, _ := dkim["signing_hosted_zone"].(string)
		if !dkimZone.MatchString(zone) {
			tokens = nil // no guessing of a target
		}
		for _, raw := range tokens {
			if token, _ := raw.(string); len(records) < maxDKIMTokens && dkimToken.MatchString(token) {
				add("dkim", "CNAME", token+"._domainkey."+identity, token+"."+zone)
			}
		}
	}
	if mail, ok := result["mail_from_attributes"].(map[string]any); ok && regionNameForm.MatchString(region) {
		domain, _ := mail["mail_from_domain"].(string)
		domain = strings.ToLower(domain)
		if validDomain(domain) && strings.HasSuffix(domain, "."+identity) {
			add("mail-from-mx", "MX", domain, "10 feedback-smtp."+region+".amazonses.com")
			add("mail-from-spf", "TXT", domain, "v=spf1 include:amazonses.com ~all")
		}
	}
}

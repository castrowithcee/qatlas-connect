package gen

import "slices"

// This file holds what a newer model added to existing tools and no tool offers yet. Offering a member means
// removing it here and describing it in the table of the tool.
const (
	reasonNewer = "added by a newer model; the tool does not offer it yet"
	deferNewer  = "added by a newer model and not curated yet"
)

// newer lists the added members of one operation, dotted below the top level, and the added values of its
// enum arguments.
type newer struct {
	in, out []string
	enums   map[string][]string
}

// withholdNewer hides the listed members and enum values of the table's operations.
func withholdNewer(t Table, added map[string]newer) Table {
	t.Operations = slices.Clone(t.Operations)
	for i := range t.Operations {
		op := &t.Operations[i]
		n := added[op.Operation]
		op.HiddenInputs, op.HiddenOutputs = slices.Clone(op.HiddenInputs), slices.Clone(op.HiddenOutputs)
		for _, m := range n.in {
			op.HiddenInputs = append(op.HiddenInputs, Hidden{Member: m, Reason: reasonNewer})
		}
		for _, m := range n.out {
			op.HiddenOutputs = append(op.HiddenOutputs, Hidden{Member: m, Reason: reasonNewer})
		}
		op.ExcludeEnum = slices.Clone(op.ExcludeEnum)
		for member, values := range n.enums {
			op.ExcludeEnum = append(op.ExcludeEnum, EnumExclusion{Member: member, Values: values, Reason: reasonNewer})
		}
	}
	return t
}

var newerIAM = map[string]newer{
	"ListRoles":                      {out: []string{"Roles.MaxSigninSessionDuration"}},
	"GetRole":                        {out: []string{"Role.MaxSigninSessionDuration"}},
	"ListInstanceProfiles":           {out: []string{"InstanceProfiles.Roles.MaxSigninSessionDuration"}},
	"GetInstanceProfile":             {out: []string{"InstanceProfile.Roles.MaxSigninSessionDuration"}},
	"ListInstanceProfilesForRole":    {out: []string{"InstanceProfiles.Roles.MaxSigninSessionDuration"}},
	"GetLoginProfile":                {out: []string{"LoginProfile.MaxSigninSessionDuration"}},
	"CreateInstanceProfile":          {out: []string{"InstanceProfile.Roles.MaxSigninSessionDuration"}},
	"GetAccountAuthorizationDetails": {out: []string{"RoleDetailList.InstanceProfileList.Roles.MaxSigninSessionDuration"}},
	"CreateRole":                     {in: []string{"MaxSigninSessionDuration"}, out: []string{"Role.MaxSigninSessionDuration"}},
	"UpdateRole":                     {in: []string{"MaxSigninSessionDuration", "ResetMaxSigninSessionDuration"}},
	"ListOpenIDConnectProviders":     {out: []string{"OpenIDConnectProviderList.IsTrustedIdentityPropagationEnabled"}},
	"GetOpenIDConnectProvider":       {out: []string{"ContextProvider", "IdentityCenterInstanceArn", "IdentityStoreArn"}},
	"ListSAMLProviders":              {out: []string{"SAMLProviderList.IsTrustedIdentityPropagationEnabled"}},
	"GetSAMLProvider":                {out: []string{"ContextProvider", "SAMLKeyHashes", "IdentityCenterInstanceArn", "IdentityStoreArn"}},
}

var newerSES = map[string]newer{
	"GetAccount":                         {out: []string{"VdmAttributes.GuardianAttributes.ActionMode", "DeliveryAttributes"}},
	"PutAccountVdmAttributes":            {in: []string{"VdmAttributes.GuardianAttributes.ActionMode"}},
	"GetConfigurationSet":                {out: []string{"TrackingOptions.MessageThreading", "DeliveryOptions.SharedPoolDeliveryMode", "ContactListOptions"}},
	"CreateConfigurationSet":             {in: []string{"TrackingOptions.MessageThreading", "DeliveryOptions.SharedPoolDeliveryMode", "ContactListOptions"}},
	"PutConfigurationSetDeliveryOptions": {in: []string{"SharedPoolDeliveryMode"}},
	"GetContactList":                     {out: []string{"Topics.SubscriptionManagement", "AttributesSchemaDetails"}},
	"CreateContactList":                  {in: []string{"Topics.SubscriptionManagement", "AttributesSchema"}},
	"UpdateContactList":                  {in: []string{"Topics.SubscriptionManagement", "AttributesSchema"}},
	"ListContacts":                       {in: []string{"Filter.AttributeFilter", "AttributesToGet"}, out: []string{"Contacts.AttributesData", "Contacts.ContactExpiryTime", "Contacts.DefaultSubscriptionStatus"}},
	"GetContact":                         {out: []string{"ContactExpiryTime", "DefaultSubscriptionStatus"}},
	"CreateContact":                      {in: []string{"DefaultSubscriptionStatus"}},
	"UpdateContact":                      {in: []string{"DefaultSubscriptionStatus"}},
	"ListRecommendations":                {out: []string{"Recommendations.RecommendationId", "Recommendations.Title", "Recommendations.Vital"}},
	"GetImportJob":                       {out: []string{"ImportDestination.ContactListDestination.EmailAddressValidation"}},
	"ListImportJobs":                     {out: []string{"ImportJobs.ImportDestination.ContactListDestination.EmailAddressValidation"}},
	"CreateImportJob":                    {in: []string{"ImportDestination.ContactListDestination.EmailAddressValidation"}},
}

var newerS3 = map[string]newer{
	"GetBucketReplication":  {out: []string{"ReplicationConfiguration.Rules.Filter.And.Not", "ReplicationConfiguration.Rules.Filter.Not", "ReplicationConfiguration.Rules.Destination.EncryptionConfiguration.UseSourceMultiRegionKey"}},
	"CreateMultipartUpload": {out: []string{"VersionId"}},
	"UploadPart":            {out: []string{"VersionId"}},
	"UploadPartCopy":        {out: []string{"VersionId"}},
	"AbortMultipartUpload":  {out: []string{"VersionId"}},
	"ListParts":             {out: []string{"VersionId"}},
	"ListMultipartUploads":  {out: []string{"Uploads.VersionId"}},
}

var newerRoute53 = map[string]newer{
	"ListHostedZones":                   {out: []string{"HostedZones.Config.HostedZoneTier", "HostedZones.Features.PublicDNSFallbackStatus", "HostedZones.Features.ChangeHistory", "HostedZones.Features.ChangeGuardrails"}},
	"ListHostedZonesByName":             {out: []string{"HostedZones.Config.HostedZoneTier", "HostedZones.Features.PublicDNSFallbackStatus", "HostedZones.Features.ChangeHistory", "HostedZones.Features.ChangeGuardrails"}},
	"GetHostedZone":                     {out: []string{"HostedZone.Config.HostedZoneTier", "HostedZone.Features.PublicDNSFallbackStatus", "HostedZone.Features.ChangeHistory", "HostedZone.Features.ChangeGuardrails"}},
	"UpdateHostedZoneComment":           {out: []string{"HostedZone.Config.HostedZoneTier", "HostedZone.Features.PublicDNSFallbackStatus", "HostedZone.Features.ChangeHistory", "HostedZone.Features.ChangeGuardrails"}},
	"CreateHostedZone":                  {in: []string{"HostedZoneConfig.HostedZoneTier", "EnablePublicDNSFallback", "ChangeGuardrails"}, out: []string{"HostedZone.Config.HostedZoneTier", "HostedZone.Features.PublicDNSFallbackStatus", "HostedZone.Features.ChangeHistory", "HostedZone.Features.ChangeGuardrails"}, enums: map[string][]string{"VPC.VPCRegion": {"sa-west-1"}}},
	"AssociateVPCWithHostedZone":        {enums: map[string][]string{"VPC.VPCRegion": {"sa-west-1"}}},
	"DisassociateVPCFromHostedZone":     {enums: map[string][]string{"VPC.VPCRegion": {"sa-west-1"}}},
	"DeleteVPCAssociationAuthorization": {enums: map[string][]string{"VPC.VPCRegion": {"sa-west-1"}}},
	"ListHostedZonesByVPC":              {enums: map[string][]string{"VPCRegion": {"sa-west-1"}}},
	"ListTagsForResource":               {enums: map[string][]string{"ResourceType": {"healthchecksource"}}},
	"ListTagsForResources":              {enums: map[string][]string{"ResourceType": {"healthchecksource"}}},
	"ChangeTagsForResource":             {enums: map[string][]string{"ResourceType": {"healthchecksource"}}},
	"GetAccountLimit":                   {enums: map[string][]string{"Type": {"MAX_HEALTH_CHECK_SOURCES_BY_OWNER"}}},
	"ListResourceRecordSets":            {out: []string{"ResourceRecordSets.AZAffinity"}},
	"ChangeResourceRecordSets":          {in: []string{"ChangeBatch.Changes.ResourceRecordSet.AZAffinity"}, enums: map[string][]string{"ChangeBatch.Changes.ResourceRecordSet.Region": {"sa-west-1"}}},
	"ListHealthChecks":                  {out: []string{"HealthChecks.HealthCheckConfig.EndpointType", "HealthChecks.HealthCheckConfig.HealthCheckSourceId"}},
	"GetHealthCheck":                    {out: []string{"HealthCheck.HealthCheckConfig.EndpointType", "HealthCheck.HealthCheckConfig.HealthCheckSourceId"}},
	"CreateHealthCheck":                 {in: []string{"HealthCheckConfig.EndpointType", "HealthCheckConfig.HealthCheckSourceId"}, out: []string{"HealthCheck.HealthCheckConfig.EndpointType", "HealthCheck.HealthCheckConfig.HealthCheckSourceId"}, enums: map[string][]string{"HealthCheckConfig.AlarmIdentifier.Region": {"sa-west-1"}}},
	"UpdateHealthCheck":                 {in: []string{"HealthCheckSourceId"}, out: []string{"HealthCheck.HealthCheckConfig.EndpointType", "HealthCheck.HealthCheckConfig.HealthCheckSourceId"}, enums: map[string][]string{"AlarmIdentifier.Region": {"sa-west-1"}}},
}

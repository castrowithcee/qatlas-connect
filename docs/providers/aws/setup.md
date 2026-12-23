---
description: >
  Guides a user through setting up the AWS provider: the secret roles of the credential, choosing least permissions, and what the connection test proves.
type: knowledge
edit: shared
created: 2026-11-06
updated: 2026-11-24
---

# Set up AWS

This page names what a connection of the `aws` provider needs. Role assumption, targets, errors, and limits are
described in the [AWS provider](README.md); the tools are described per group: the
[Security Token Service](sts.md), [Identity and Access Management](iam.md), [Simple Email Service](ses.md), and
[Amazon S3](s3.md), and [Amazon Route 53](route53.md).

## Configuration

A connection of this provider needs a credential with these secret roles and targets.

| Secret role | Required | Meaning |
| --- | --- | --- |
| `access_key_id` | yes | Access key ID of an IAM user, or of temporary credentials (`AKIA...`, `ASIA...`). |
| `secret_access_key` | yes | The secret access key that belongs to it. |
| `session_token` | no | Session token of temporary credentials. Leave it unset for a long-term IAM user key. |
| `role_arn` | no | ARN of an IAM role of the bound account to assume, `arn:aws:iam::<account>:role/<name>`. Not a secret; it is a role because the configuration model keeps no other per-credential setting. |
| `external_id` | no | External ID the role's trust policy requires. Treated as a secret. Only valid together with `role_arn`. |

Every value is registered with the redactor. No tool, argument, result, error text, or log line carries a
credential. The service has no base URL of your own: leave `base_url` out, since every endpoint comes from a fixed
table and any other value is refused.

Use an IAM identity with the least permissions the tools you enable need. The STS tools need no permission except
`sts:DecodeAuthorizationMessage` for the decode tool.

### IAM

Each [IAM tool](iam.md) needs the permission `iam:<action>` of its AWS action, for example `iam:ListUsers` for
`aws.iam.user.list` and `iam:GetAccessKeyLastUsed` for `aws.iam.access-key.get-last-used`. A policy that grants
`iam:List*` and `iam:Get*` covers every IAM read, but also reads that are not tools yet; grant the single actions to
stay narrow. The recommended profile `read` needs `iam:ListUsers`, `iam:GetUser`, `iam:ListUserTags`,
`iam:ListGroups`, `iam:GetGroup`, `iam:ListGroupsForUser`, `iam:ListRoles`, `iam:GetRole`, `iam:ListRoleTags`,
`iam:ListAccessKeys`, and `iam:GetAccessKeyLastUsed`.

The policy tools need `iam:ListPolicies`, `iam:GetPolicy`, `iam:ListPolicyTags`, `iam:ListEntitiesForPolicy`,
`iam:ListPolicyVersions`, `iam:GetPolicyVersion`, `iam:ListAttached{User,Group,Role}Policies`,
`iam:List{User,Group,Role}Policies`, `iam:Get{User,Group,Role}Policy`, and for the simulation
`iam:SimulateCustomPolicy`, `iam:SimulatePrincipalPolicy`, `iam:GetContextKeysForCustomPolicy`, and
`iam:GetContextKeysForPrincipalPolicy`. They are not part of the profile `read`.

The [account and identity provider tools](iam.md#account-state-identity-providers-and-further-reads) need
`iam:GetAccountSummary`, `iam:GetAccountAuthorizationDetails`, `iam:GetAccountPasswordPolicy`,
`iam:ListAccountAliases`, `iam:GetAccountProperties`, `iam:ListOpenIDConnectProviders`,
`iam:GetOpenIDConnectProvider`, `iam:ListOpenIDConnectProviderTags`, `iam:ListSAMLProviders`, `iam:GetSAMLProvider`,
`iam:ListSAMLProviderTags`, `iam:ListServerCertificates`, `iam:GetServerCertificate`,
`iam:ListServerCertificateTags`, `iam:GetMFADevice`, `iam:ListMFADeviceTags`, `iam:ListVirtualMFADevices`,
`iam:ListInstanceProfileTags`, `iam:GetServiceLinkedRoleDeletionStatus`, `iam:GetRoleTemplateVersion`,
`iam:GetHumanReadableSummary`, `iam:GetOutboundWebIdentityFederationInfo`, `iam:ListOrganizationsFeatures`,
`iam:GetOrganizationsAccessReport`, `iam:GetDelegationRequest`, and `iam:ListDelegationRequests`, each for its own
tool. `iam:GetAccountAuthorizationDetails` returns every policy document of the account, so grant it with care. They
are not part of the profile `read`.

The [report tools](iam.md#reports) need `iam:GenerateCredentialReport`, `iam:GetCredentialReport`,
`iam:GenerateServiceLastAccessedDetails`, `iam:GetServiceLastAccessedDetails`,
`iam:GetServiceLastAccessedDetailsWithEntities`, and `iam:ListPoliciesGrantingServiceAccess`, each for its own tool.
The two generate tools are listed-only and need confirmation. They are not part of the profile `read`.

The [role tools](iam.md#roles-and-instance-profiles) need `iam:CreateRole`, `iam:UpdateRole`,
`iam:UpdateAssumeRolePolicy`, `iam:PutRolePermissionsBoundary`, `iam:DeleteRolePermissionsBoundary`, `iam:TagRole`,
`iam:UntagRole`, `iam:DeleteRole`, `iam:CreateInstanceProfile`, `iam:DeleteInstanceProfile`,
`iam:AddRoleToInstanceProfile`, and `iam:RemoveRoleFromInstanceProfile`, each for its own tool. Creating with tags
also needs `iam:TagRole` or `iam:TagInstanceProfile`, and adding a role to an instance profile also needs
`iam:PassRole` for that role. The own-role check calls `sts:GetCallerIdentity`, which needs no permission. Grant
only the actions of the tools the connection lists.

The [policy tools](iam.md#policies) need `iam:CreatePolicy`, `iam:DeletePolicy`, `iam:CreatePolicyVersion`,
`iam:SetDefaultPolicyVersion`, `iam:DeletePolicyVersion`, `iam:TagPolicy`, `iam:UntagPolicy`,
`iam:Attach{User,Group,Role}Policy`, `iam:Detach{User,Group,Role}Policy`, `iam:Put{User,Group,Role}Policy`,
`iam:Delete{User,Group,Role}Policy`, `iam:PutUserPermissionsBoundary`, and `iam:DeleteUserPermissionsBoundary`, each
for its own tool. Creating a policy with tags also needs `iam:TagPolicy`. The own-identity check calls
`sts:GetCallerIdentity`, which needs no permission. Grant only the actions of the tools the connection lists.

The [user and group tools](iam.md#users-and-groups) need `iam:UpdateUser`, `iam:DeleteUser`, `iam:TagUser`,
`iam:UntagUser`, `iam:CreateGroup`, `iam:UpdateGroup`, `iam:DeleteGroup`, `iam:AddUserToGroup`, and
`iam:RemoveUserFromGroup`, each for its own tool. The own-user check calls `sts:GetCallerIdentity`, which needs no
permission. Grant only the actions of the tools the connection lists.

The [access key tools](iam.md#access-keys) need `iam:UpdateAccessKey` and `iam:DeleteAccessKey`, each for its own
tool. The own-key check needs no call to AWS. Grant only the actions of the tools the connection lists.

The [account setting tools](iam.md#account-settings) need `iam:UpdateAccountPasswordPolicy`,
`iam:DeleteAccountPasswordPolicy`, `iam:CreateAccountAlias`, `iam:DeleteAccountAlias`,
`iam:DeleteOpenIDConnectProvider`, and `iam:DeleteSAMLProvider`, each for its own tool.

### Account

The [region tools](account.md) need `account:ListRegions`, `account:GetRegionOptStatus`, `account:EnableRegion`, and
`account:DisableRegion`, each for its own tool. `account:EnableRegion` and `account:DisableRegion` change the account;
grant them only when the connection should opt regions in or out. The [contact tools](account.md#contacts-and-account-information)
need `account:GetAccountInformation` and `account:PutAccountName` (`information.get`, `name.put`),
`account:GetContactInformation` and `account:PutContactInformation` (`contact-information`),
`account:GetAlternateContact`, `account:PutAlternateContact`, and `account:DeleteAlternateContact` (`alternate-contact`),
and `account:GetPrimaryEmail` (`primary-email.get`). The `Put` and `Delete` actions change who receives billing,
operations, and security notices of AWS; grant them only when the connection should manage contacts. The tools act on
the bound account only.

### SES

Each [SES tool](ses.md) needs the permission `ses:<Operation>` of its AWS operation: `ses:ListEmailIdentities`,
`ses:GetEmailIdentity`, `ses:ListTagsForResource`, `ses:GetEmailIdentityPolicies`, `ses:CreateEmailIdentityPolicy`,
`ses:UpdateEmailIdentityPolicy`, `ses:DeleteEmailIdentityPolicy`, `ses:CreateEmailIdentity`,
`ses:DeleteEmailIdentity`, `ses:PutEmailIdentityDkimAttributes`, `ses:PutEmailIdentityDkimSigningAttributes`,
`ses:PutEmailIdentityMailFromAttributes`, `ses:PutEmailIdentityFeedbackAttributes`,
`ses:PutEmailIdentityConfigurationSetAttributes`, `ses:TagResource`, `ses:UntagResource`, `ses:ListConfigurationSets`,
`ses:GetConfigurationSet`, `ses:CreateConfigurationSet`, `ses:DeleteConfigurationSet`,
`ses:PutConfigurationSetDeliveryOptions`, `ses:PutConfigurationSetReputationOptions`,
`ses:PutConfigurationSetSendingOptions`, `ses:PutConfigurationSetSuppressionOptions`,
`ses:PutConfigurationSetTrackingOptions`, `ses:PutConfigurationSetVdmOptions`,
`ses:PutConfigurationSetArchivingOptions`, `ses:GetConfigurationSetEventDestinations`,
`ses:ListSuppressedDestinations`, `ses:GetSuppressedDestination`, `ses:PutSuppressedDestination`,
`ses:DeleteSuppressedDestination`, `ses:ListEmailTemplates`, `ses:GetEmailTemplate`, `ses:CreateEmailTemplate`,
`ses:UpdateEmailTemplate`, `ses:DeleteEmailTemplate`, `ses:TestRenderEmailTemplate`, `ses:ListContactLists`,
`ses:GetContactList`, `ses:CreateContactList`, `ses:UpdateContactList`, `ses:DeleteContactList`, `ses:ListContacts`,
`ses:GetContact`, `ses:CreateContact`, `ses:UpdateContact`, `ses:DeleteContact`, `ses:SendEmail`, and
`ses:SendBulkEmail`, each for its own tool. `ses:TagResource`, `ses:UntagResource`, and
`ses:ListTagsForResource` also serve the tags of configuration sets. Creating an identity, a configuration set, a template,
or a contact list with tags also needs `ses:TagResource`. `configuration-set.create` with `contact_list_options` needs
`ses:CreateConfigurationSet` on the contact list as well, and `import-job.create` with `email_address_validation` also
needs `ses:GetEmailAddressInsights` and `ses:GetSuppressedDestination`. No permission for creating, changing, or deleting event destinations is needed: those
actions are not tools. The account tools need `ses:GetAccount`, `ses:PutAccountDetails`,
`ses:PutAccountSendingAttributes`, `ses:PutAccountSuppressionAttributes`, `ses:PutAccountDedicatedIpWarmupAttributes`,
and `ses:PutAccountVdmAttributes`. The dedicated IP tools need `ses:GetDedicatedIps`, `ses:GetDedicatedIp`,
`ses:ListDedicatedIpPools`, `ses:GetDedicatedIpPool`, `ses:CreateDedicatedIpPool`, `ses:DeleteDedicatedIpPool`,
`ses:PutDedicatedIpInPool`, `ses:PutDedicatedIpWarmupAttributes`, and `ses:PutDedicatedIpPoolScalingAttributes`, each for
its own tool; dedicated IP addresses are charged by AWS and the tools retrieve no price. The [deliverability tools](ses-deliverability.md) need `ses:BatchGetMetricData`,
`ses:GetMessageInsights`, `ses:GetEmailAddressInsights`, `ses:GetBlacklistReports`, `ses:GetDomainStatisticsReport`,
`ses:GetDomainDeliverabilityCampaign`, `ses:ListDomainDeliverabilityCampaigns`, `ses:ListRecommendations`,
`ses:GetDeliverabilityDashboardOptions`, `ses:PutDeliverabilityDashboardOption`, `ses:GetDeliverabilityTestReport`,
`ses:ListDeliverabilityTestReports`, and `ses:CreateDeliverabilityTestReport`; the job tools `ses:GetImportJob`,
`ses:ListImportJobs`, `ses:GetExportJob`, `ses:ListExportJobs`, `ses:CreateImportJob`, `ses:CreateExportJob`, and
`ses:CancelExportJob`, which also need `s3:ListBucket` on the bucket of the job for its owner check; and the certificate tools
`ses:ListEmailIdentityCertificates`, `ses:AssociateEmailIdentityCertificate`, and
`ses:DisassociateEmailIdentityCertificate`; the tenant tools `ses:GetTenant`, `ses:ListTenants`,
`ses:ListTenantResources`, `ses:ListResourceTenants`, `ses:CreateTenant`, `ses:DeleteTenant`,
`ses:CreateTenantResourceAssociation`, `ses:DeleteTenantResourceAssociation`, and `ses:PutTenantSuppressionAttributes`; and
the reputation tools `ses:GetReputationEntity`, `ses:ListReputationEntities`,
`ses:UpdateReputationEntityCustomerManagedStatus`, and `ses:UpdateReputationEntityPolicy`, each for its own tool. The multi-region endpoint tools need
`ses:ListMultiRegionEndpoints`, `ses:GetMultiRegionEndpoint`, `ses:CreateMultiRegionEndpoint`, and
`ses:DeleteMultiRegionEndpoint`; creating an endpoint also needs `iam:CreateServiceLinkedRole` for `ses.amazonaws.com`
and `ses:TagResource` with tags, and AWS charges for global endpoints. The dashboard subscription, the inbox placement
tests, and Virtual Deliverability Manager are charged by AWS; the tools need confirmation where they start a charge and
retrieve no price. The identity policy write tools and the deletes of an identity and of a contact list are offered only when the tools list
of the connection names them, the send tools by the effect `execute`. Grant only the actions of the tools the connection offers. An account without production
access is in the SES sandbox and sends only to verified recipients.

**Troubleshooting: the sandbox.** SES rejects mail to an address that is not verified while `aws.ses.account.get`
reports `production_access_enabled` false for the region. The status is separate for every region, so check the region
you send from. Verify the recipient identity, or request production access with `aws.ses.account.put-details`, which
needs `ses:PutAccountDetails` and confirmation. AWS reviews the request and the decision can take a while; read
`aws.ses.account.get` again and look at `details.review_details`. `AccessDenied` on a call names the missing
`ses:` permission.

### S3

Each [S3 tool](s3.md) needs the permission `s3:<Action>` for the bucket (`arn:aws:s3:::<bucket>`), except `bucket.list`,
which needs `s3:ListAllMyBuckets` on all resources. The reads need `s3:ListAllMyBuckets` (`bucket.list`),
`s3:ListBucket` (`bucket.head`), `s3:GetBucketLocation`, `s3:GetBucketVersioning`, `s3:GetEncryptionConfiguration`,
`s3:GetBucketTagging`, `s3:GetBucketPublicAccessBlock`, `s3:GetLifecycleConfiguration` (`lifecycle.get`),
`s3:GetBucketCORS` (`cors.get`), `s3:GetBucketAcl` (`acl.get`), `s3:GetBucketWebsite`, `s3:GetBucketLogging` (`logging.get`), `s3:GetBucketNotification` (`notification.get`),
`s3:GetReplicationConfiguration` (`replication.get`), `s3:GetBucketOwnershipControls`, `s3:GetAccelerateConfiguration`,
`s3:GetBucketRequestPayment`, `s3:GetBucketObjectLockConfiguration` (`object-lock.get`), `s3:GetObjectRetention` and
`s3:GetObjectLegalHold` (`object-retention.get` and `object-legal-hold.get`, for the object `arn:aws:s3:::<bucket>/<key>`), `s3:GetBucketPolicy` (`bucket-policy.get`), and `s3:GetBucketPolicyStatus` (`bucket-policy.get-status`), `s3:GetInventoryConfiguration` (`inventory.list` and `inventory.get`), `s3:GetAnalyticsConfiguration` (`analytics.list` and `analytics.get`), `s3:GetMetricsConfiguration` (`metrics.list` and `metrics.get`), and `s3:GetIntelligentTieringConfiguration` (`intelligent-tiering.list` and `intelligent-tiering.get`), each for its own tool. The object reads need `s3:ListBucket` (`object.list`), `s3:ListBucketVersions` (`object.list-versions`),
`s3:GetObject` (`object.head`, and `s3:GetObjectVersion` for a version; `object.get-attributes` also needs
`s3:GetObjectAttributes`), `s3:GetObjectTagging` (`object-tagging.get`), and `s3:GetObjectAcl` (`object-acl.get`), for
the object `arn:aws:s3:::<bucket>/<key>` except the two lists. The writes and the object download need:

| Tool | Permission |
| --- | --- |
| `aws.s3.object.upload` | `s3:PutObject` on `arn:aws:s3:::<bucket>/<key>`; with `tagging` also `s3:PutObjectTagging`; with `server_side_encryption` `aws:kms` also `kms:GenerateDataKey` and `kms:Decrypt` on the key |
| `aws.s3.object.download` | `s3:GetObject` on `arn:aws:s3:::<bucket>/<key>` (`s3:GetObjectVersion` with `version_id`); for an object with SSE-KMS also `kms:Decrypt` on the key. It is a read, but also needs a directory in `files.write` |
| `aws.s3.multipart-upload.create`, `aws.s3.multipart-upload.upload-part`, `aws.s3.multipart-upload.complete` | `s3:PutObject` on `arn:aws:s3:::<bucket>/<key>`; with `tagging` also `s3:PutObjectTagging`; with `aws:kms` also `kms:GenerateDataKey` and `kms:Decrypt` on the key |
| `aws.s3.multipart-upload.upload-part-copy` | `s3:PutObject` on the destination, `s3:GetObject` (`s3:GetObjectVersion` for a version) on the source, and `s3:ListBucket` on the source bucket (the `HeadBucket` before the copy) |
| `aws.s3.multipart-upload.abort` | `s3:AbortMultipartUpload` |
| `aws.s3.multipart-upload.list-parts` | `s3:ListMultipartUploadParts` |
| `aws.s3.multipart-upload.list` | `s3:ListBucketMultipartUploads` on the bucket |
| `aws.s3.bucket.create` | `s3:CreateBucket` |
| `aws.s3.bucket.delete` | `s3:DeleteBucket` |
| `aws.s3.versioning.put` | `s3:PutBucketVersioning` |
| `aws.s3.encryption.put`, `aws.s3.encryption.delete` | `s3:PutEncryptionConfiguration` |
| `aws.s3.tagging.put`, `aws.s3.tagging.delete` | `s3:PutBucketTagging` |
| `aws.s3.public-access-block.put` | `s3:PutBucketPublicAccessBlock` and `s3:GetBucketPublicAccessBlock` (the read before the change) |
| `aws.s3.ownership.put` | `s3:PutBucketOwnershipControls` |
| `aws.s3.object-lock.put` | `s3:PutBucketObjectLockConfiguration` |
| `aws.s3.object-retention.put` | `s3:PutObjectRetention` |
| `aws.s3.object-legal-hold.put` | `s3:PutObjectLegalHold` |
| `aws.s3.lifecycle.put`, `aws.s3.lifecycle.delete` | `s3:PutLifecycleConfiguration` |
| `aws.s3.cors.put`, `aws.s3.cors.delete` | `s3:PutBucketCORS` |
| `aws.s3.bucket-policy.put` | `s3:PutBucketPolicy` and `s3:GetBucketPolicyStatus` (the read after the change) |
| `aws.s3.bucket-policy.delete` | `s3:DeleteBucketPolicy` |
| `aws.s3.object.copy` | `s3:GetObject` (`s3:GetObjectVersion` for a version) on the source, `s3:ListBucket` on the source bucket (the `HeadBucket` before the copy), and `s3:PutObject` on the destination; with tags also `s3:GetObjectTagging` and `s3:PutObjectTagging` |
| `aws.s3.object.delete`, `aws.s3.object.delete-many` | `s3:DeleteObject` (`s3:DeleteObjectVersion` for a version) |
| `aws.s3.object.restore` | `s3:RestoreObject` |
| `aws.s3.object-tagging.put` | `s3:PutObjectTagging` (`s3:PutObjectVersionTagging` for a version) |
| `aws.s3.object-tagging.delete` | `s3:DeleteObjectTagging` (`s3:DeleteObjectVersionTagging` for a version) |
| `aws.s3.request-payment.put` | `s3:PutBucketRequestPayment` |
| `aws.s3.inventory.put` | `s3:PutInventoryConfiguration`, and `s3:ListBucket` on the destination bucket (the `HeadBucket` before the change) |
| `aws.s3.inventory.delete` | `s3:PutInventoryConfiguration` |
| `aws.s3.analytics.put` | `s3:PutAnalyticsConfiguration`, and `s3:ListBucket` on the destination bucket (the `HeadBucket` before the change) |
| `aws.s3.analytics.delete` | `s3:PutAnalyticsConfiguration` |
| `aws.s3.metrics.put`, `aws.s3.metrics.delete` | `s3:PutMetricsConfiguration` |
| `aws.s3.intelligent-tiering.put`, `aws.s3.intelligent-tiering.delete` | `s3:PutIntelligentTieringConfiguration` |
| `aws.s3.accelerate.put` | `s3:PutAccelerateConfiguration` |

The bucket policy write tools and the deletes of a bucket and of objects are offered only when the tools list of the connection names them. Creating with tags also needs `s3:PutBucketTagging`. Setting a KMS key also needs the permissions the key's policy
requires for the identity. Grant only the actions of the tools the connection offers; a policy such as `s3:*` also
grants every object action.

### Route 53

Each [Route 53 tool](route53.md) needs the permission `route53:<Action>` of its AWS operation. The permissions
`route53:ListHostedZones` (`hosted-zone.list`), `route53:ListHostedZonesByName`, `route53:GetHostedZone`,
`route53:GetHostedZoneCount`, `route53:GetChange`, `route53:ListTagsForResource`, `route53:ListResourceRecordSets`
(`record-set.list`), `route53:TestDNSAnswer` (`dns-answer.test`), `route53:ListHealthChecks`, `route53:GetHealthCheck`,
`route53:GetHealthCheckCount`, `route53:GetHealthCheckStatus`, `route53:GetHealthCheckLastFailureReason`, `route53:GetDNSSEC` (`dnssec.get`), `route53:ListQueryLoggingConfigs`, `route53:GetQueryLoggingConfig`, `route53:ListReusableDelegationSets`, `route53:GetReusableDelegationSet`, `route53:GetReusableDelegationSetLimit`, `route53:ListTrafficPolicies`, `route53:GetTrafficPolicy`, `route53:ListTrafficPolicyVersions`, `route53:ListTrafficPolicyInstances`, `route53:ListTrafficPolicyInstancesByHostedZone`, `route53:ListTrafficPolicyInstancesByPolicy`, `route53:GetTrafficPolicyInstance`, `route53:GetTrafficPolicyInstanceCount`, `route53:ListCidrCollections`, `route53:ListCidrLocations`, `route53:ListCidrBlocks`, `route53:GetAccountLimit`, `route53:GetHostedZoneLimit`, `route53:ListGeoLocations`, `route53:GetGeoLocation`, `route53:GetCheckerIpRanges`, `route53:ListHostedZonesByVPC`, `route53:ListVPCAssociationAuthorizations`, and `route53:ListTagsForResources` (`tag.list-many`) read. The writes need:

| Tool | Permission |
| --- | --- |
| `aws.route53.hosted-zone.create` | `route53:CreateHostedZone`; for a private zone also `ec2:DescribeVpcs`, `ec2:DescribeRegions`, and `route53:AssociateVPCWithHostedZone` |
| `aws.route53.hosted-zone.update-comment` | `route53:UpdateHostedZoneComment` |
| `aws.route53.hosted-zone.delete` | `route53:DeleteHostedZone` |
| `aws.route53.hosted-zone.associate-vpc` | `route53:AssociateVPCWithHostedZone`; also `ec2:DescribeVpcs` for the VPC |
| `aws.route53.hosted-zone.disassociate-vpc` | `route53:DisassociateVPCFromHostedZone`; also `ec2:DescribeVpcs` for the VPC |
| `aws.route53.vpc-association-authorization.delete` | `route53:DeleteVPCAssociationAuthorization` |
| `aws.route53.tag.change` | `route53:ChangeTagsForResource` |
| `aws.route53.record-set.change` | `route53:ChangeResourceRecordSets` |
| `aws.route53.health-check.create` | `route53:CreateHealthCheck` |
| `aws.route53.health-check.update` | `route53:UpdateHealthCheck`, for a private `ip_address` also `route53:GetHealthCheck` |
| `aws.route53.health-check.delete` | `route53:DeleteHealthCheck` |
| `aws.route53.traffic-policy.create` | `route53:CreateTrafficPolicy` |
| `aws.route53.traffic-policy.create-version` | `route53:CreateTrafficPolicyVersion` |
| `aws.route53.traffic-policy.update-comment` | `route53:UpdateTrafficPolicyComment` |
| `aws.route53.traffic-policy.delete` | `route53:DeleteTrafficPolicy` |
| `aws.route53.delegation-set.create` | `route53:CreateReusableDelegationSet` |
| `aws.route53.delegation-set.delete` | `route53:DeleteReusableDelegationSet` |
| `aws.route53.cidr-collection.create` | `route53:CreateCidrCollection` |
| `aws.route53.cidr-collection.change` | `route53:ChangeCidrCollection` |
| `aws.route53.cidr-collection.delete` | `route53:DeleteCidrCollection` |
| `aws.route53.traffic-policy-instance.create` | `route53:CreateTrafficPolicyInstance` |
| `aws.route53.traffic-policy-instance.update` | `route53:UpdateTrafficPolicyInstance` |
| `aws.route53.traffic-policy-instance.delete` | `route53:DeleteTrafficPolicyInstance` |
| `aws.route53.dnssec.enable` | `route53:EnableHostedZoneDNSSEC` |
| `aws.route53.dnssec.disable` | `route53:DisableHostedZoneDNSSEC` |
| `aws.route53.key-signing-key.create` | `route53:CreateKeySigningKey`; also `kms:DescribeKey`, `kms:GetPublicKey`, `kms:Sign`, and `kms:CreateGrant` on the KMS key |
| `aws.route53.key-signing-key.activate` | `route53:ActivateKeySigningKey`; also the `kms` permissions above on the KMS key |
| `aws.route53.key-signing-key.deactivate` | `route53:DeactivateKeySigningKey` |
| `aws.route53.key-signing-key.delete` | `route53:DeleteKeySigningKey`; also the `kms` permissions above on the KMS key |
| `aws.route53.query-logging-config.create` | `route53:CreateQueryLoggingConfig`; AWS also requires `logs:CreateLogDelivery` |
| `aws.route53.query-logging-config.delete` | `route53:DeleteQueryLoggingConfig` |

Route 53 permissions name hosted zones as `arn:aws:route53:::hostedzone/<id>`, health checks as
`arn:aws:route53:::healthcheck/<id>`, traffic policies as `arn:aws:route53:::trafficpolicy/<id>` (the other traffic policy writes take that resource), and changes as `arn:aws:route53:::change/<id>`; `route53:CreateHostedZone`,
`route53:CreateTrafficPolicy`, `route53:ListHostedZones`, `route53:GetHostedZoneCount`, `route53:CreateHealthCheck`, `route53:ListHealthChecks`, and
`route53:GetHealthCheckCount`, `route53:ListQueryLoggingConfigs`, `route53:ListReusableDelegationSets`, `route53:ListTrafficPolicies`, `route53:ListTrafficPolicyInstances`, `route53:GetTrafficPolicyInstanceCount`, `route53:ListCidrCollections`, `route53:GetAccountLimit`, `route53:ListGeoLocations`, `route53:GetGeoLocation`, `route53:GetCheckerIpRanges`, and `route53:ListHostedZonesByVPC` apply to all resources. The tag tools need `route53:ListTagsForResource` (`route53:ListTagsForResources` for `tag.list-many`) and
`route53:ChangeTagsForResource` for health checks as for zones. `route53:ListHostedZonesByVPC` also needs `ec2:DescribeVpcs` for the VPC. Grant only the actions of the tools the connection offers; a policy such as `route53:*` also
grants every change of the records of a zone. The `kms` permissions are the minimum the policy of the identity needs on the
one KMS key in `us-east-1`; the DNSSEC writes and the delete of a hosted zone are listed-only and need the tools to be named in the connection's tools list.

**The log group policy.** A query logging configuration needs a CloudWatch Logs log group in `us-east-1` of the bound
account, which the connection must allow, and a resource policy of CloudWatch Logs that allows the service principal
`route53.amazonaws.com` to `logs:CreateLogStream` and `logs:PutLogEvents` on the group. The tools create neither; without
the policy Route 53 refuses with `InsufficientCloudWatchLogsResourcePolicy`.

**The KMS key policy.** Route 53 uses the key through the service principal, so the key policy of the KMS key, not
the identity policy, must allow `dnssec-route53.amazonaws.com` to `kms:DescribeKey`, `kms:GetPublicKey`, `kms:Sign`,
and `kms:CreateGrant` (the grant with the condition `kms:GrantIsForAWSResource` true), and the statement should limit the
service with the condition keys `aws:SourceAccount` (the bound account) and `aws:SourceArn` (`arn:aws:route53:::hostedzone/*`). The key must be an asymmetric `ECC_NIST_P256` key for signing and verifying in
`us-east-1`. Without that, `key-signing-key.create`, `key-signing-key.activate`, and `dnssec.enable` are refused by Route 53, as
`InvalidKMSArn` or `InvalidKeySigningKeyStatus` (the exact code is not measured): add the principal to the key policy, then repeat the call. Qatlas does not
create or change the KMS key.

## Connection test

The test assumes the role if one is configured, calls `sts:GetCallerIdentity` at the STS endpoint of the first
listed region, and checks that the account is the bound one. It is free and needs no permission. **It proves the
credential and the account only.** It proves neither the permissions for any other service nor that the other
listed regions are enabled for the account.

A credential of another account is reported as a test error that says so, since that refusal has no class of its
own. Every other failure is reported by its class.


---
description: >
  Describes the tools of the AWS SES v2 group: reading, creating, configuring, tagging, and deleting sender identities with DKIM and MAIL FROM, the account status, the sandbox, the production access request and the account attributes, creating and configuring configuration sets, reading their event destinations, managing the suppression list, dedicated IP addresses and pools with their costs and warm-up, email templates, contact lists with topics, contacts and their privacy, tenants with their resources and suppression attributes, reputation entities with their sending status and policy, multi-region (global) endpoints with the region check and their cost, sending mail with confirmation, costs, and no automatic repetition, the identity, address, ARN, archive, and domain checks, the DNS help derived from checked values, and what is never a tool.
type: knowledge
edit: shared
created: 2026-11-11
updated: 2026-11-14
---

# Simple Email Service

Group `ses`, the SES v2 API. SES is regional: every tool takes an optional `region`, which may be left out when the
connection lists exactly one region and otherwise must name an allowed one. Every permission a tool needs is listed in
[Set up AWS](setup.md#ses). The tools manage the sender identities (domains and email addresses), the configuration sets, the suppression list,
the email templates, the contact lists with their topics, the contacts, and the multi-region endpoints of the bound account, read and change the account
status of one region, keep tenants, and set the sending status and policy of reputation entities, and send mail. The tools
for deliverability, metrics, insights, import and export jobs, and identity certificates are described in [SES deliverability, metrics, and jobs](ses-deliverability.md).

## Tools

Reads need no confirmation. Every other tool needs confirmation. The three identity policy tools that write,
`email-identity.delete`, and `contact-list.delete` are listed-only: a connection offers them only when its tools list names each one exactly, not by effect or prefix. The
send tools have the effect `execute`, which no connection offers by default.

| Tool | AWS operation | Effect | Confirmation |
| --- | --- | --- | --- |
| `aws.ses.email-identity.list` | `ListEmailIdentities` | read | no |
| `aws.ses.email-identity.get` | `GetEmailIdentity` | read | no |
| `aws.ses.email-identity.list-tags` | `ListTagsForResource` | read | no |
| `aws.ses.email-identity-policy.list` | `GetEmailIdentityPolicies` | read | no |
| `aws.ses.email-identity-policy.create` | `CreateEmailIdentityPolicy` | create, not repeated | yes, listed-only |
| `aws.ses.email-identity-policy.update` | `UpdateEmailIdentityPolicy` | update | yes, listed-only |
| `aws.ses.email-identity-policy.delete` | `DeleteEmailIdentityPolicy` | delete, not repeated | yes, listed-only |
| `aws.ses.email-identity.create` | `CreateEmailIdentity` | create, not repeated | yes |
| `aws.ses.email-identity.delete` | `DeleteEmailIdentity` | delete, not repeated | yes, listed-only |
| `aws.ses.email-identity.put-dkim-attributes` | `PutEmailIdentityDkimAttributes` | update | yes |
| `aws.ses.email-identity.put-dkim-signing-attributes` | `PutEmailIdentityDkimSigningAttributes` | update | yes |
| `aws.ses.email-identity.put-mail-from-attributes` | `PutEmailIdentityMailFromAttributes` | update | yes |
| `aws.ses.email-identity.put-feedback-attributes` | `PutEmailIdentityFeedbackAttributes` | update | yes |
| `aws.ses.email-identity.put-configuration-set-attributes` | `PutEmailIdentityConfigurationSetAttributes` | update | yes |
| `aws.ses.email-identity.tag` | `TagResource` | update | yes |
| `aws.ses.email-identity.untag` | `UntagResource` | update | yes |
| `aws.ses.email.send` | `SendEmail` | execute, not repeated | yes |
| `aws.ses.email.send-bulk` | `SendBulkEmail` | execute, not repeated | yes |
| `aws.ses.account.get` | `GetAccount` | read | no |
| `aws.ses.account.put-details` | `PutAccountDetails` | update | yes |
| `aws.ses.account.put-sending-attributes` | `PutAccountSendingAttributes` | update | yes |
| `aws.ses.account.put-suppression-attributes` | `PutAccountSuppressionAttributes` | update | yes |
| `aws.ses.account.put-dedicated-ip-warmup-attributes` | `PutAccountDedicatedIpWarmupAttributes` | update | yes |
| `aws.ses.account.put-vdm-attributes` | `PutAccountVdmAttributes` | update | yes |
| `aws.ses.dedicated-ip.list` | `GetDedicatedIps` | read | no |
| `aws.ses.dedicated-ip.get` | `GetDedicatedIp` | read | no |
| `aws.ses.dedicated-ip-pool.list` | `ListDedicatedIpPools` | read | no |
| `aws.ses.dedicated-ip-pool.get` | `GetDedicatedIpPool` | read | no |
| `aws.ses.dedicated-ip-pool.create` | `CreateDedicatedIpPool` | create, not repeated | yes |
| `aws.ses.dedicated-ip-pool.delete` | `DeleteDedicatedIpPool` | delete, not repeated | yes |
| `aws.ses.dedicated-ip.put-in-pool` | `PutDedicatedIpInPool` | update | yes |
| `aws.ses.dedicated-ip.put-warmup-attributes` | `PutDedicatedIpWarmupAttributes` | update | yes |
| `aws.ses.dedicated-ip-pool.put-scaling-attributes` | `PutDedicatedIpPoolScalingAttributes` | update | yes |

### Configuration sets and suppression

| Tool | AWS operation | Effect | Confirmation |
| --- | --- | --- | --- |
| `aws.ses.configuration-set.list` | `ListConfigurationSets` | read | no |
| `aws.ses.configuration-set.get` | `GetConfigurationSet` | read | no |
| `aws.ses.configuration-set.create` | `CreateConfigurationSet` | create, not repeated | yes |
| `aws.ses.configuration-set.delete` | `DeleteConfigurationSet` | delete, not repeated | yes |
| `aws.ses.configuration-set.put-delivery-options` | `PutConfigurationSetDeliveryOptions` | update | yes |
| `aws.ses.configuration-set.put-reputation-options` | `PutConfigurationSetReputationOptions` | update | yes |
| `aws.ses.configuration-set.put-sending-options` | `PutConfigurationSetSendingOptions` | update | yes |
| `aws.ses.configuration-set.put-suppression-options` | `PutConfigurationSetSuppressionOptions` | update | yes |
| `aws.ses.configuration-set.put-tracking-options` | `PutConfigurationSetTrackingOptions` | update | yes |
| `aws.ses.configuration-set.put-vdm-options` | `PutConfigurationSetVdmOptions` | update | yes |
| `aws.ses.configuration-set.put-archiving-options` | `PutConfigurationSetArchivingOptions` | update | yes |
| `aws.ses.configuration-set-event-destination.get` | `GetConfigurationSetEventDestinations` | read | no |
| `aws.ses.suppressed-destination.list` | `ListSuppressedDestinations` | read | no |
| `aws.ses.suppressed-destination.get` | `GetSuppressedDestination` | read | no |
| `aws.ses.suppressed-destination.put` | `PutSuppressedDestination` | create | yes |
| `aws.ses.suppressed-destination.delete` | `DeleteSuppressedDestination` | delete, not repeated | yes |

`aws.ses.email-identity.create` with tags also needs `ses:TagResource`. A create or delete whose outcome is unclear
is not repeated: read the identity, its policies, or the configuration set first.

### Templates, contact lists, and contacts

| Tool | AWS operation | Effect | Confirmation |
| --- | --- | --- | --- |
| `aws.ses.email-template.list` | `ListEmailTemplates` | read | no |
| `aws.ses.email-template.get` | `GetEmailTemplate` | read | no |
| `aws.ses.email-template.test-render` | `TestRenderEmailTemplate` | read, sends nothing | no |
| `aws.ses.email-template.create` | `CreateEmailTemplate` | create, not repeated | yes |
| `aws.ses.email-template.update` | `UpdateEmailTemplate` | update | yes |
| `aws.ses.email-template.delete` | `DeleteEmailTemplate` | delete, not repeated | yes |
| `aws.ses.contact-list.list` | `ListContactLists` | read | no |
| `aws.ses.contact-list.get` | `GetContactList` | read | no |
| `aws.ses.contact-list.create` | `CreateContactList` | create, not repeated | yes |
| `aws.ses.contact-list.update` | `UpdateContactList` | update | yes |
| `aws.ses.contact-list.delete` | `DeleteContactList` | delete, not repeated | yes, listed-only |
| `aws.ses.contact.list` | `ListContacts` | read | no |
| `aws.ses.contact.get` | `GetContact` | read | no |
| `aws.ses.contact.create` | `CreateContact` | create, not repeated | yes |
| `aws.ses.contact.update` | `UpdateContact` | update | yes |
| `aws.ses.contact.delete` | `DeleteContact` | delete, not repeated | yes |

`create` of a template or a contact list with tags also needs `ses:TagResource`. A create or delete whose outcome is
unclear is not repeated: read the template, list, or contact first. The list tools of templates, contact lists, and
contacts page with `page_size` (at most 100) and `cursor`.

## Tenants and reputation

A tenant groups identities, configuration sets, and email templates of the bound account and has a sending status of its
own. A reputation entity holds the reputation of one such resource. Reads need no confirmation; every other tool of this
section needs it.

| Tool | AWS operation | Effect | Confirmation |
| --- | --- | --- | --- |
| `aws.ses.tenant.get` | `GetTenant` | read | no |
| `aws.ses.tenant.list` | `ListTenants` | read | no |
| `aws.ses.tenant-resource.list` | `ListTenantResources` | read | no |
| `aws.ses.resource-tenant.list` | `ListResourceTenants` | read | no |
| `aws.ses.tenant.create` | `CreateTenant` | create, not repeated | yes |
| `aws.ses.tenant.delete` | `DeleteTenant` | delete, not repeated | yes |
| `aws.ses.tenant-resource.associate` | `CreateTenantResourceAssociation` | create, not repeated | yes |
| `aws.ses.tenant-resource.disassociate` | `DeleteTenantResourceAssociation` | delete, not repeated | yes |
| `aws.ses.tenant-suppression-attributes.put` | `PutTenantSuppressionAttributes` | update | yes |
| `aws.ses.reputation-entity.get` | `GetReputationEntity` | read | no |
| `aws.ses.reputation-entity.list` | `ListReputationEntities` | read | no |
| `aws.ses.reputation-entity.update-customer-managed-status` | `UpdateReputationEntityCustomerManagedStatus` | update | yes |
| `aws.ses.reputation-entity.update-policy` | `UpdateReputationEntityPolicy` | update | yes |

The list tools page by cursor with a page size of up to 100. A tenant name has at most 64 characters. A tenant
resource is an identity, a configuration set, or an email template; `resource_arn` of the association tools and of
`aws.ses.resource-tenant.list` must be the ARN of one of them (`arn:aws:ses:<region>:<account>:identity/<name>`,
`configuration-set/<name>`, or `template/<name>`) in the bound account and in an allowed region of the connection; a
tenant ARN is refused there. `reputation_entity_reference` takes the same ARNs and also a tenant ARN
(`arn:aws:ses:<region>:<account>:tenant/<name>/<id>`), the usual case. Another account, region, service, or partition is
refused before any request.

`reputation_entity_policy` of `update-policy` must be one of the three policies SES manages, in an allowed region:
`arn:aws:ses:<region>:aws:reputation-policy/none`, `standard`, or `strict`. `none` never pauses sending automatically,
`standard` pauses it on severe findings, `strict` on any finding. Any other ARN, an ARN of the bound account included, is
refused before any request.

**Costs.** AWS charges each tenant per month on top of the sending price, depending on the volume of mail; see the SES
pricing page. The tool needs confirmation and retrieves no price.

`aws.ses.reputation-entity.update-customer-managed-status` with `DISABLED` stops sending for the entity, `ENABLED` or
`REINSTATED` allows it again; `update-policy` sets the policy that decides when SES pauses sending. Either can pause or
release the sending of a tenant. Causes and names in the answers are untrusted data. How tenant pausing and the
reputation policies behave has not been proven against a live account.

## Account status and the sandbox

SES accounts are separate per region. `aws.ses.account.get` returns for one region:

- `production_access_enabled`: false means the region is in the SES sandbox, where SES sends only to verified
  addresses and domains and the quota is small. True means production.
- `send_quota`: `max24_hour_send`, `max_send_rate` per second, and `sent_last24_hours`.
- `sending_enabled` and `enforcement_status` (the reputation state of the account).
- `details`: the production access request (`mail_type`, `website_url`, `contact_language`,
  `additional_contact_email_addresses`) and `review_details` with the review `status` and `case_id`. It is data of the
  account owner and untrusted.
- `suppression_attributes`, `vdm_attributes`, `dedicated_ip_auto_warmup_enabled`, and `pricing_attributes`.

## Requesting production access

`aws.ses.account.put-details` submits the request for one region and needs confirmation. It takes `mail_type`
(`MARKETING` or `TRANSACTIONAL`) and `website_url`, both required, and optionally `contact_language` (`EN` or `JA`),
`additional_contact_email_addresses` (up to four), and `production_access_enabled`. The use case text is deprecated by
AWS and not offered. What goes to AWS is the region, the mail type, the website, the contact language, and the contact
addresses; the contact addresses go only to AWS and are not recipients of any mail. The tool sends no mail and does not
answer AWS on your behalf. The confirmation text of the call names the region and the submitted values, how many
contact addresses go to AWS, whether production access is requested, and that AWS reviews the request.

AWS reviews the request, and the decision can take a while; how long, and why a request is refused, are not proven
against a live account. Call `aws.ses.account.get` again and read `details.review_details`. The request is idempotent:
the same call can be repeated.

## Account attributes

Each tool needs confirmation and acts on the account of the region it names. The confirmation text of each call names
the region and the new value, and marks switching off sending and enabling VDM:

- `put-sending-attributes`: `sending_enabled`. False stops all sending of the account in that region.
- `put-suppression-attributes`: `suppressed_reasons` (`BOUNCE`, `COMPLAINT`) and `validation_attributes`.
- `put-dedicated-ip-warmup-attributes`: `auto_warmup_enabled`.
- `put-vdm-attributes`: `vdm_attributes` with `vdm_enabled` and optionally the dashboard and guardian switches. Virtual
  Deliverability Manager costs extra on top of the sending price; the price is not retrieved by the tool.

`PutAccountPricingAttributes` is not offered.

## Dedicated IP addresses and pools

A dedicated IP address sends the mail of one account only, so its sending reputation is the account's own. Pools group
the addresses of one region; the tools read the addresses and pools, create and delete pools, move an address to a pool,
set the warm-up percentage of an address, and set the scaling mode of a pool. They act on the account of the region they
name. Pool names are 1 to 64 letters, digits, underscores, and hyphens; an address is given as text of up to 45
characters. Both are checked for length before the call.

- **Cost.** AWS charges dedicated IP addresses on top of the sending price; the price is on the SES pricing page and is
  not retrieved by the tools. Creating a pool and switching a pool to `MANAGED` are the actions that can bring addresses
  into the account, and their confirmation text says so.
- **Scaling mode.** `STANDARD` leaves the addresses of a pool to you. In `MANAGED` mode SES adds and removes addresses
  as the sending volume changes.
- **Warm-up.** A new address has no reputation. `put-warmup-attributes` sets the share of mail (`warmup_percentage`, 0
  to 100) that goes over the address while it warms up; `dedicated-ip.get` shows `warmup_status` (`IN_PROGRESS`,
  `DONE`, or `NOT_APPLICABLE`) and the percentage. Automatic warm-up of new addresses is an account attribute, set with
  `aws.ses.account.put-dedicated-ip-warmup-attributes`.
- **Reputation.** `put-in-pool` moves the address with its history, so mail of the destination pool is sent from an
  address with the reputation of its earlier use.
- Every write needs confirmation, and the confirmation names the region and the pool or address. `create` and `delete`
  are not repeated after an unclear outcome: read the pool first.
- The lists page through `cursor` and `page_size` (up to 100).

## Multi-region endpoints

| Tool | AWS operation | Effect | Confirmation |
| --- | --- | --- | --- |
| `aws.ses.multi-region-endpoint.list` | `ListMultiRegionEndpoints` | read | no |
| `aws.ses.multi-region-endpoint.get` | `GetMultiRegionEndpoint` | read | no |
| `aws.ses.multi-region-endpoint.create` | `CreateMultiRegionEndpoint` | create, not repeated | yes |
| `aws.ses.multi-region-endpoint.delete` | `DeleteMultiRegionEndpoint` | delete, not repeated | yes |

A multi-region endpoint (global endpoint) splits the sending of the account between its primary region, the `region` of
the call, and one secondary region, and moves traffic away from an impaired region. The tools read and manage it from
the primary region; `list` pages with `page_size` and `cursor`. `create` takes `endpoint_name` (1 to 64 letters, digits,
hyphens, and underscores), `details.routes_details` with exactly one entry `{"region": ...}` for the secondary region,
and optional `tags`. Both regions, the one of the call and the one in `routes_details`, must be allowed by the
connection, else the call is refused before any request. The tool does not copy identities, configuration sets, or
sending limits to the secondary region; they must match in both regions. SES also needs the permission to create a
service-linked role. Sending through an endpoint is not offered (see below). Global endpoints are expected to cost more
than single-region sending for the same volume; see the [SES pricing page](https://aws.amazon.com/ses/pricing/), the
price is not retrieved by the tools. The confirmation names the tool, not the arguments: show `endpoint_name` and the
regions to the user before confirming.

## Checks before the call

- **Identity form.** `email_identity` must be a domain name or an email address of a domain: letters, digits, dots, and
  hyphens, and for an address also `+` and `_` in the local part. Anything else is refused before any request.
- **ARN.** The tools that take `resource_arn` (`aws.ses.email-identity.tag`, `untag`, `list-tags`) accept the ARN of an
  SES identity (`arn:aws:ses:<region>:<account>:identity/<name>`) or of a configuration set
  (`arn:aws:ses:<region>:<account>:configuration-set/<name>`) in the bound account and in an allowed region of the
  connection. The same three tools tag configuration sets; their IDs name the identity for historical reasons. Another
  account, another region, or another resource type is refused.
- **Multi-region regions.** `aws.ses.multi-region-endpoint.create` accepts only regions the connection allows, for the
  call and for `details.routes_details[].region`.
- **Configuration set name.** `configuration_set_name` must be 1 to 64 letters, digits, underscores, or hyphens.
- **Archive ARN.** `archive_arn` of `put-archiving-options`, and `archiving_options.archive_arn` of
  `configuration-set.create`, must be the ARN of a mail archive
  (`arn:aws:ses:<region>:<account>:mailmanager-archive/a-...`) in the bound account and an allowed region. Another
  account, another region, or another resource type is refused.
- **Tracking domain.** `custom_redirect_domain` of `put-tracking-options`, and `tracking_options.custom_redirect_domain`
  of `configuration-set.create`, is checked only for the form of a domain name. SES checks that you own it. `create`
  requires the domain in `tracking_options` unless `message_threading` is given.
- **Reply rule set.** `tracking_options.message_threading.reply_rule_set_arn` of `configuration-set.create` must be the
  ARN of a Mail Manager rule set in the bound account and in the region of the call.
- **Send ARNs.** The identity ARNs of the send tools (`from_email_address_identity_arn`,
  `feedback_forwarding_email_address_identity_arn`) must name an SES identity, and a `template_arn` a template, in the
  bound account and an allowed region. Sending with an identity of another account (sending authorization) is
  therefore not possible.
- **Recipients.** A call sends to at most 50 recipients, To, Cc, and Bcc together and across every destination of a
  bulk call, the per-message limit of the
  [SES quotas](https://docs.aws.amazon.com/ses/latest/dg/quotas.html). More recipients take more calls, each
  confirmed on its own.
- **Addresses.** Every sender, reply-to, and recipient address must be `local@domain` or `Display Name
  <local@domain>`, 7-bit ASCII as SES requires: an RFC 5322 dot-atom local part of at most 64 characters, a domain
  name (Punycode for a Unicode domain), at most 254 characters. A display name is printable ASCII without `"(),:;<>@[\]`
  or is quoted; other characters need MIME encoded-word. The feedback address takes no display name.
- **Size.** A message above 40 MB, the SES v2 limit, is refused.

## Sending mail

`send` sends one mail with simple content (subject, text, HTML, headers, attachments), raw MIME content, or a template: a stored one by
name or ARN, or one given inline, with template data. `send-bulk` sends one template to several destinations, each its
own mail with its own recipients, template data, headers, and tags, and returns status and message ID per destination;
one destination can fail while others succeed.

- **What leaves the account.** Region, sender, recipients (To, Cc, Bcc), subject or template, configuration set, and
  content go to AWS and from there to the recipients and their mail providers. A sent mail cannot be taken back. The
  tool fetches no URL from the content and runs nothing in it.
- **Confirmation.** Each call needs confirmation of exactly its request. The confirmation text is built from the
  arguments of the call, without a request to AWS: region, sender, the number of recipients (To, Cc, and Bcc, and for
  `send-bulk` also the number of destinations), the first recipient addresses with the number of the rest, subject or
  template, configuration set, the price per 1,000 mails with the number of mails of the call, and that the send
  cannot be undone and is not repeated. Long values and long recipient lists are shortened, and the template data and
  the mail text are not quoted. The tool description covers the rest: the sandbox and the limits.
- **Headers.** `From`, `Sender`, `To`, `Cc`, `Bcc`, `Reply-To`, `Return-Path`, and `Subject` are refused in every
  headers list of both tools, in any case: the arguments for sender, recipients, reply-to and feedback address, and
  subject set them. Other headers pass.
- **Raw MIME content.** `send` also takes `content.raw.data`, base64 MIME content, as the only content form: `raw`
  together with `simple` or `template` is refused. The tool reads the content before any request and refuses it
  unless: it parses as a message; the top level has exactly one `From` header (no `Bcc`, no `Return-Path`; header
  names are compared without case, repeated and folded headers included); the base64 text is at most 10,000,000
  characters (about 7.5 MB decoded); and the multipart parts parse (at most 5 levels, 200 parts) and hold at most 10
  attachments over all levels. Only the top-level headers count, as they are the ones SES sends. The recipients are
  always those of `destination`, never the headers. The tool does not sign or change the content, does not look into
  the attachments, and fetches no URL from it. The confirmation adds the sender address of the `From` header, cut like
  the other addresses, with its display name shortened beside it, so a long display name cannot hide the address, the
  subject, and the number of attachments with as many of their names as the length bound of the confirmation leaves
  room for, the rest counted. All values are decoded and cleaned of control characters; the content itself is never
  quoted in the confirmation, in an error, or in a log. The sender identity still has to be verified in SES and, with
  `from_email_address_identity_arn`, in the bound account. These rules have not been proven against a live account.
- **Costs.** According to the [AWS price list](https://aws.amazon.com/ses/pricing/), 0.10 USD per 1,000 mails, each
  recipient counted, plus 0.12 USD per GB of attachments.
- **Sandbox.** An account without production access sends only to verified recipients, at most 200 mails a day and one
  per second.
- **No automatic repetition.** A send is never repeated, not after a rate limit, a timeout, or a server error. A
  timeout, a server-side failure, or an answer that cannot be read says that the mail may have gone out: check, for
  example with the recipient, before sending again. The SES refusals (message rejected, MAIL FROM domain not
  verified, sending paused, account suspended) mean the mail was not sent.
- **Pace.** Sends of one connection and region start at least one second apart, the sandbox rate, so no account
  exceeds its rate through the tool. A faster account that still hits its limit gets a rate limit that is not repeated.

## Identity policies

`create` and `update` check the `policy` document before any call; a document that breaks a rule is refused and
nothing is sent. The rules hold for every statement, whatever its `Effect`:

- A principal is only the bound account (its 12-digit ID or `arn:aws:iam::<account>:root`), a user or a role of the bound
  account, or an AWS service principal `<name>.amazonaws.com`.
- A service principal needs, in the same statement, `aws:SourceAccount` with exactly the bound account under
  `StringEquals`, or `aws:SourceArn` with only ARNs of the bound account (the account field spelled out, no `*` or `?`)
  under `ArnEquals`, `ArnLike`, or `StringEquals`. Values are a string or a list. Condition keys are compared without
  case, and two spellings of one key in an operator are refused. `ForAnyValue:`, `ForAllValues:`, and `...IfExists`
  operators on these keys are refused.
- Refused: `*` in any form, `NotPrincipal`, `Federated`, `CanonicalUser` and every principal type except `AWS` and
  `Service`, another account, a service without the condition, a wildcard in the account field, a missing `Principal`,
  invalid JSON, a key twice in one object, an element the policy grammar does not define, and a document above 131072
  characters.

A refusal names the rule and the statement by position, never a value of the document. `delete` takes the identity and
the policy name and needs no document. `ses:CreateEmailIdentityPolicy`, `ses:UpdateEmailIdentityPolicy`, and
`ses:DeleteEmailIdentityPolicy` are the permissions.

## DNS help

`get` and `create` return `dns_records`, the records to create at the DNS provider. They are derived by the tool, not
copied from the answer:

- Names come from the identity the caller gave, in lowercase.
- A DKIM CNAME is `<token>._domainkey.<identity>`, pointing to `<token>.<signing_hosted_zone>`. SES uses different
  DKIM zones per region and identity (`dkim.amazonses.com`, `dkim.eu-central-2.amazonses.com`), so the zone is the
  `signing_hosted_zone` of the answer. It is taken only in the form `dkim.amazonses.com` or
  `dkim.<label>.amazonses.com` in lowercase; with another value or none, there are no DKIM records. A token must be
  20 to 64 lowercase letters and digits, and at most eight records are listed.
- A configured MAIL FROM domain, which must be a subdomain of the identity, gives an MX record
  `10 feedback-smtp.<region>.amazonses.com` and a TXT record `v=spf1 include:amazonses.com ~all`.
- An email address needs no records of its own and gives none.

## Configuration sets

A configuration set groups sending settings that mail uses when a sender names the set or an identity has it as its
default. `create` takes every option as a structured argument: `tracking_options`, `delivery_options`,
`reputation_options`, `sending_options`, `tags`, `suppression_options`, `vdm_options`, `archiving_options`,
`message_security_options`, and `contact_list_options`. `get` returns the options and the tags; `contact_list_options`
is left out when the set applies no list. `contact_list_options` and `tracking_options.message_threading` can only be
set with `create`. Each other option except message security has its own `put-...` tool;
`put-delivery-options` also sets `shared_pool_delivery_mode`, which is unchanged when left out. `delete` removes the set
with its event destinations; mail that names it afterwards is rejected. `put-sending-options` with `sending_enabled`
false pauses sending with the set. `UpdateConfigurationSet` of the SES API is not offered yet.

Event destinations are read only. `aws.ses.configuration-set-event-destination.get` returns the destinations of a set,
including their targets; the answer is untrusted data. These actions are not tools, because an event destination sends
the events of a configuration set to SNS, Firehose, EventBridge, or Pinpoint and so carries data out of the account:

- `CreateConfigurationSetEventDestination`
- `UpdateConfigurationSetEventDestination`
- `DeleteConfigurationSetEventDestination`

## Suppression list

The account-level suppression list holds addresses SES no longer sends to after a bounce or a complaint. `list` filters
by `reasons` (`BOUNCE`, `COMPLAINT`), `start_date`, and `end_date` (RFC 3339 timestamps) and pages like the other lists,
with a page size of up to 1000. `get` returns one entry. `put` adds an address with a reason, after which SES no longer
sends mail to it. `delete` removes an address: it receives mail again after the call, also when it bounced or
complained before.

Email addresses are personal data. The suppression tools carry the data class `aws-ses-recipient-data`, and entries of
the list, including their attributes, are untrusted data. The suppression tools act on the list of the account; the list of a
tenant is set with `aws.ses.tenant-suppression-attributes.put`.

## Email templates

A template has a `subject`, a `text`, and an `html` part with `{{placeholders}}`. `create` and `update` check the content
for size only, never for meaning: markup, scripts, and links pass, and no URL in a template is ever fetched. Each of
`html` and `text` is limited to 512000 characters (the 500 KB template limit of SES, which the API model does not
state); more is refused before any request.
`update` replaces the whole content, so give every part to keep. `get` and `test-render` return template content as
untrusted data, and a part longer than 131072 characters is cut, which `truncated` reports. `test-render` takes
`template_data` as JSON text, renders the template, and sends no mail.

## Contact lists and topics

A contact list holds contacts and topics. A topic has a `topic_name`, a `display_name`, a `description`, and a
`default_subscription_status` (`OPT_IN` or `OPT_OUT`) that applies to contacts who state no preference for it.
`create` also takes `topics[].subscription_management`, which cannot be changed for an existing topic, and
`attributes_schema`, a map of attribute name to type (`STRING`, `NUMBER`, `BOOLEAN`, `DATE`). `get` returns the
management of each topic and the schema as `attributes_schema_details`, with the status of each attribute.
`contact-list.update` replaces the topics and the description: the topics given replace all existing ones, and what is
left out is removed. `attributes_schema` is the exception: it is unchanged when left out, a map replaces the whole
schema, and `{}` removes it. SES refuses to remove a topic a configuration set uses, and to change the schema while an
attribute is `PENDING`. Deleting a list with `contact-list.delete` deletes all its contacts too; SES refuses it while a
configuration set uses the list.

## Contacts and privacy

A contact is an email address in one list, with `topic_preferences` (`OPT_IN` or `OPT_OUT` per topic), `unsubscribe_all`,
and `attributes_data`, JSON text; `create` and `update` also take `default_subscription_status` (`INHERIT` or
`OPT_OUT`), which `get` and `list` return. The email address is limited to 254 characters. `contact.update` replaces
preferences, state, and attributes, so what is left out is reset; `default_subscription_status` is unchanged when left
out. `contact.list` filters by `filtered_status` and `topic_filter`. Contacts are
added one by one with `contact.create` or from a file in S3 with [`import-job.create`](ses-deliverability.md).

Email addresses and attributes are personal data. They are classified as recipient data (`aws-ses-recipient-data`) in the
tool risk, are returned to the caller by `list` and `get`, and reach the agent's context. Read contacts
only when the task needs them, and keep the list and attribute names free of personal data. Contact attributes, names,
and descriptions are untrusted data.

## Not offered

- No key material of your own (BYODKIM): the selector and the private key are not arguments, and the origin `EXTERNAL`
  is not offered. Easy DKIM keys are generated by SES, with `RSA_1024_BIT` or `RSA_2048_BIT` for the next key.
- Creating, changing, and deleting event destinations of a configuration set, as listed above.
- Changing the account pricing attributes is not a tool of this group yet.
- Setting the message security options of a configuration set (`UpdateConfigurationSet`) is not a tool yet.
- `SendCustomVerificationEmail` is never a tool: it would send mail to any address given as an argument. The custom
  verification email templates (`Create`, `Update`, `Delete`, `Get`, and `ListCustomVerificationEmailTemplates`) are not
  tools either, since they only serve that mail.
- No multi-region endpoint (`EndpointId`): it has a host of its own outside the endpoint table and needs another
  signature. A send goes to the regional endpoint of the call.

## Limits

- An account without production access is in the SES sandbox and sends only to verified recipients and from verified
  identities. `aws.ses.account.get` shows it; only AWS lifts it, after it reviews the request.
- Delivery, bounces, and the sandbox behaviour of the send tools have not been proven against a live account.
- DKIM and domain verification take time after the records exist. How long, and the sandbox behaviour, have not been
  proven against a live account.
- How the options of a configuration set affect deliverability has not been proven against a live account.
- Dedicated IP addresses, their cost, and their warm-up have not been proven against a live account.
- Everything SES returns, including the identity policies, the event destinations, and the suppression list, is
  untrusted data.

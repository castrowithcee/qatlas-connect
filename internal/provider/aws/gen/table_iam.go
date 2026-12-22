package gen

import "slices"

// iamTable curates the IAM model. The tools read identities and the metadata of their credentials:
// users, groups, roles, instance profiles, access keys, MFA devices, SSH public keys, signing certificates,
// and service-specific credentials. A secret, a password, a seed, or a private key is never a field, and the
// operations that create or change a credential are excluded for good. The role tools create, change, and
// delete roles and instance profiles, and the policy tools create, change, tag, and delete managed policies and
// their versions, attach and detach them, write inline policies, and set the permissions boundary of a user, and the user tools rename, tag, and
// delete users and create, rename, and delete groups and their members, and the account write tools set the password policy and alias and delete identity providers; all
// are listed-only and with confirmation. The account tools read the account
// summary, password policy, identity providers, server certificates, and delegation requests. The report tools
// generate and read the credential report and the service last accessed reports; their generators are
// listed-only and need confirmation. The remaining operations wait for the IAM tools that follow: credentials, the account, and the Organizations and
// root actions; the
// completeness test runs on the whole table, so a new IAM operation shows up.
var iamTable = withholdNewer(Table{
	Service: "iam", Segment: "iam", Geltung: Global,
	Operations: slices.Concat(iamIdentityTools, iamPolicyTools, iamRoleTools, iamPolicyWriteTools, iamUserWriteTools, iamAccessKeyTools, iamAccountTools, iamAccountWriteTools, iamReportTools),
	// IAM returns policy documents percent-encoded. A trust policy is decoded to JSON text and cut at 32 KiB;
	// it is untrusted like every provider content.
	URLEncoded: []URLEncoded{{Shape: "policyDocumentType", MaxLen: 32 << 10}},
	Exclude: []Omission{
		{Operation: "AcceptDelegationRequest", Reason: "accepts access for another account; cross-account access is never granted through a tool"},
		{Operation: "AddClientIDToOpenIDConnectProvider", Reason: "widens which clients an identity provider may sign in for; trust in an outside identity is never granted through a tool"},
		{Operation: "ChangePassword", Reason: "takes the password of an IAM user as an argument; a password never passes through a tool"},
		{Operation: "CreateAccessKey", Reason: "returns the secret access key of the new key; a credential never appears in a result"},
		{Operation: "CreateDelegationRequest", Reason: "asks for access to the account across account boundaries; cross-account access is never granted through a tool"},
		{Operation: "CreateLoginProfile", Reason: "takes the console password of an IAM user as an argument; a password never passes through a tool"},
		{Operation: "CreateOpenIDConnectProvider", Reason: "adds an identity provider that is trusted to sign in to the account; trust in an outside identity is never granted through a tool"},
		{Operation: "CreateSAMLProvider", Reason: "takes the private key of the SAML provider as an argument; a private key never passes through a tool"},
		{Operation: "CreateServiceSpecificCredential", Reason: "returns the password or secret of the new service credential; a credential never appears in a result"},
		{Operation: "CreateUser", Reason: "adds an IAM user, a new identity that can hold credentials; the user of an application outside AWS is created by a person"},
		{Operation: "CreateVirtualMFADevice", Reason: "returns the seed and QR code of the virtual MFA device, which authenticate as the device"},
		{Operation: "DeactivateMFADevice", Reason: "removes the MFA device of an IAM user and with it the second factor of its sign-in; multi-factor authentication is never changed through a tool"},
		{Operation: "DeleteLoginProfile", Reason: "removes the console password of an IAM user; a password and its sign-in are never changed through a tool"},
		{Operation: "EnableMFADevice", Reason: "takes one-time codes of an MFA device; enrolling a device is a step of the person who holds it"},
		{Operation: "EnableOutboundWebIdentityFederation", Reason: "lets the account issue identity tokens to outside parties; access to the outside is never opened through a tool"},
		{Operation: "ResetServiceSpecificCredential", Reason: "returns the new password or secret of the service credential; a credential never appears in a result"},
		{Operation: "ResyncMFADevice", Reason: "takes one-time codes of an MFA device; resynchronizing a device is a step of the person who holds it"},
		{Operation: "SendDelegationToken", Reason: "sends a token that grants access across account boundaries; a token never passes through a tool"},
		{Operation: "UpdateLoginProfile", Reason: "takes the console password of an IAM user as an argument; a password never passes through a tool"},
		{Operation: "UpdateOpenIDConnectProviderThumbprint", Reason: "changes which server certificates the account trusts for an identity provider; trust in an outside identity is never changed through a tool"},
		{Operation: "UpdateSAMLProvider", Reason: "takes the private key of the SAML provider as an argument; a private key never passes through a tool"},
		{Operation: "UploadSSHPublicKey", Reason: "adds a key that authenticates an IAM user over SSH; a new credential is never created through a tool"},
		{Operation: "UploadServerCertificate", Reason: "takes the private key of the certificate as an argument; a private key never passes through a tool"},
		{Operation: "UploadSigningCertificate", Reason: "adds a certificate that authenticates requests of an IAM user; a new credential is never created through a tool"},
	},
	Defer: []Omission{
		{Operation: "AcquireRole", Reason: deferIAM},
		{Operation: "AssociateDelegationRequest", Reason: deferIAM},
		{Operation: "CreateServiceLinkedRole", Reason: deferIAM},
		{Operation: "DeleteSSHPublicKey", Reason: deferIAM},
		{Operation: "DeleteServerCertificate", Reason: deferIAM},
		{Operation: "DeleteServiceLinkedRole", Reason: deferIAM},
		{Operation: "DeleteServiceSpecificCredential", Reason: deferIAM},
		{Operation: "DeleteSigningCertificate", Reason: deferIAM},
		{Operation: "DeleteVirtualMFADevice", Reason: deferIAM},
		{Operation: "DisableOrganizationsRootCredentialsManagement", Reason: deferIAM},
		{Operation: "DisableOrganizationsRootSessions", Reason: deferIAM},
		{Operation: "DisableOutboundWebIdentityFederation", Reason: deferIAM},
		{Operation: "EnableOrganizationsRootCredentialsManagement", Reason: deferIAM},
		{Operation: "EnableOrganizationsRootSessions", Reason: deferIAM},
		{Operation: "GenerateOrganizationsAccessReport", Reason: deferIAM},
		{Operation: "PutAccountProperties", Reason: deferIAM},
		{Operation: "RejectDelegationRequest", Reason: deferIAM},
		{Operation: "RemoveClientIDFromOpenIDConnectProvider", Reason: deferIAM},
		{Operation: "SetSecurityTokenServicePreferences", Reason: deferIAM},
		{Operation: "TagInstanceProfile", Reason: deferIAM},
		{Operation: "TagMFADevice", Reason: deferIAM},
		{Operation: "TagOpenIDConnectProvider", Reason: deferIAM},
		{Operation: "TagSAMLProvider", Reason: deferIAM},
		{Operation: "TagServerCertificate", Reason: deferIAM},
		{Operation: "UntagInstanceProfile", Reason: deferIAM},
		{Operation: "UntagMFADevice", Reason: deferIAM},
		{Operation: "UntagOpenIDConnectProvider", Reason: deferIAM},
		{Operation: "UntagSAMLProvider", Reason: deferIAM},
		{Operation: "UntagServerCertificate", Reason: deferIAM},
		{Operation: "UpdateDelegationRequest", Reason: deferIAM},
		{Operation: "UpdateRoleDescription", Reason: deferIAM},
		{Operation: "UpdateSSHPublicKey", Reason: deferIAM},
		{Operation: "UpdateServerCertificate", Reason: deferIAM},
		{Operation: "UpdateServiceSpecificCredential", Reason: deferIAM},
		{Operation: "UpdateSigningCertificate", Reason: deferIAM},
		{Operation: "CreateWorkloadIdentityProvider", Reason: deferNewer},
		{Operation: "CreateWorkloadIdentityProviderOutboundSigner", Reason: deferNewer},
		{Operation: "CreateWorkloadIdentityTemplate", Reason: deferNewer},
		{Operation: "DeleteWorkloadIdentityProvider", Reason: deferNewer},
		{Operation: "DeleteWorkloadIdentityProviderOutboundSigner", Reason: deferNewer},
		{Operation: "DeleteWorkloadIdentityProviderResourcePolicy", Reason: deferNewer},
		{Operation: "DeleteWorkloadIdentityTemplate", Reason: deferNewer},
		{Operation: "DeleteWorkloadIdentityTemplateAttestationPolicy", Reason: deferNewer},
		{Operation: "DisableOrganizationLevelResources", Reason: deferNewer},
		{Operation: "DisableWorkloadIdentityProviderOutboundSigner", Reason: deferNewer},
		{Operation: "EnableOrganizationLevelResources", Reason: deferNewer},
		{Operation: "EnableWorkloadIdentityProviderOutboundSigner", Reason: deferNewer},
		{Operation: "GetWorkloadIdentityProvider", Reason: deferNewer},
		{Operation: "GetWorkloadIdentityProviderDeletionStatus", Reason: deferNewer},
		{Operation: "GetWorkloadIdentityProviderResourcePolicy", Reason: deferNewer},
		{Operation: "GetWorkloadIdentityTemplate", Reason: deferNewer},
		{Operation: "GetWorkloadIdentityTemplateAttestationPolicy", Reason: deferNewer},
		{Operation: "ListWorkloadIdentityProviderOutboundSigners", Reason: deferNewer},
		{Operation: "ListWorkloadIdentityProviderTags", Reason: deferNewer},
		{Operation: "ListWorkloadIdentityProviders", Reason: deferNewer},
		{Operation: "ListWorkloadIdentityTemplateTags", Reason: deferNewer},
		{Operation: "ListWorkloadIdentityTemplates", Reason: deferNewer},
		{Operation: "PutWorkloadIdentityProviderResourcePolicy", Reason: deferNewer},
		{Operation: "PutWorkloadIdentityTemplateAttestationPolicy", Reason: deferNewer},
		{Operation: "TagWorkloadIdentityProvider", Reason: deferNewer},
		{Operation: "TagWorkloadIdentityTemplate", Reason: deferNewer},
		{Operation: "UntagWorkloadIdentityProvider", Reason: deferNewer},
		{Operation: "UntagWorkloadIdentityTemplate", Reason: deferNewer},
		{Operation: "UpdateOpenIDConnectProvider", Reason: deferNewer},
		{Operation: "UpdateWorkloadIdentityProviderOutboundSigner", Reason: deferNewer},
	},
}, newerIAM)

const deferIAM = "left for the IAM tools that follow: changes and Organizations and root actions"

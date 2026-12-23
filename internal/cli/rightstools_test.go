package cli

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// rightsProducts maps a prefix of the lists below to the provider prefixes it stands for.
var rightsProducts = map[string][]string{"forge.": {"forgejo.", "gitea."}}

// rightsGivingTools give or change rights of persons, teams, or services on an account, project, or repository.
var rightsGivingTools = []string{
	"aws.iam.attached-policy.attach-to-group", "aws.iam.attached-policy.attach-to-role",
	"aws.iam.attached-policy.attach-to-user",
	"aws.iam.group.add-user", "aws.iam.inline-policy.put-for-group", "aws.iam.inline-policy.put-for-role",
	"aws.iam.inline-policy.put-for-user", "aws.iam.instance-profile.add-role", "aws.iam.policy-version.create",
	"aws.iam.policy-version.set-default", "aws.iam.role.create", "aws.iam.role.put-permissions-boundary",
	"aws.iam.role.update-trust-policy", "aws.iam.user.put-permissions-boundary", "aws.s3.bucket-policy.put",
	"aws.ses.email-identity-policy.create", "aws.ses.email-identity-policy.update",
	"bookstack.content-permissions.update", "bookstack.roles.create", "bookstack.roles.update",
	"bookstack.users.update", "excalidraw-plus.users.update", "forge.collaborators.add", "forge.team-members.add",
	"github.actions-access.set", "github.collaborators.add", "github.collaborators.update",
	"github.organization-invitations.create", "github.organization-members.set-role",
	"github.organization-roles.assign", "github.project-collaborators.update", "github.projects.link-team",
	"github.team-members.add", "github.team-members.invite",
	"github.team-repositories.set", "github.teams.create", "github.teams.update",
	"github.workflow-permissions.update", "google.ads.customer-user-accesses.update",
	"google.analytics.access-bindings.update", "google.cloud.iam-bindings.add-member",
	"google.cloud.iam-bindings.change-role", "google.merchant.users.update",
	"google.tag-manager.user-permissions.update", "infomaniak.chat.channel-members.roles",
	"infomaniak.chat.team-members.roles", "infomaniak.drive.access.grant", "infomaniak.drive.access.update",
	"make.connection-access.set", "matomo.access.set", "matomo.capabilities.add", "n8n.project-members.add",
	"n8n.project-members.set-role", "n8n.users.set-role", "nextcloud.calendar.calendars.share",
	"nextcloud.contacts.address-books.share", "nextcloud.deck.acl.add", "nextcloud.deck.acl.update",
	"nextcloud.shares.shares.create", "nextcloud.shares.shares.update", "nextcloud.talk.files.share",
	"penpot.members.set-role", "twenty-crm.roles.create", "twenty-crm.roles.set-field-permissions",
	"twenty-crm.roles.set-object-permissions", "twenty-crm.roles.set-permission-flags", "twenty-crm.roles.update",
	"forge.repository-teams.add", "forge.team-repositories.add", "forge.teams.create", "forge.teams.update",
	"google.ads.product-link-invitations.update", "google.business-profile.account-admins.update",
	"google.business-profile.location-admins.update",
}

// rightsRevokingTools take rights away, so they have the effect delete.
var rightsRevokingTools = []string{
	"aws.iam.group.remove-user", "aws.iam.inline-policy.delete-for-group", "aws.iam.inline-policy.delete-for-role",
	"aws.iam.inline-policy.delete-for-user", "aws.iam.instance-profile.remove-role",
	"aws.s3.bucket-policy.delete", "aws.ses.email-identity-policy.delete", "bookstack.roles.delete",
	"bookstack.users.delete", "excalidraw-plus.users.remove", "forge.collaborators.remove",
	"forge.deploy-keys.delete", "forge.org-members.remove", "forge.repository-teams.remove",
	"forge.team-members.remove", "forge.team-repositories.remove", "github.collaborators.remove",
	"github.deploy-keys.delete", "github.organization-invitations.cancel", "github.organization-members.remove",
	"github.outside-collaborators.remove", "github.repository-invitations.cancel", "github.team-members.remove",
	"github.team-repositories.remove", "github.teams.delete", "google.ads.customer-user-access-invitations.remove",
	"google.ads.customer-manager-links.update", "google.ads.customer-user-accesses.remove", "google.analytics.access-bindings.batch-delete",
	"google.analytics.access-bindings.delete", "google.business-profile.account-admins.delete",
	"google.business-profile.location-admins.delete", "google.cloud.iam-bindings.remove-member",
	"google.merchant.users.delete", "google.tag-manager.user-permissions.delete",
	"infomaniak.chat.channel-members.remove", "infomaniak.drive.access.revoke", "matomo.capabilities.remove",
	"matomo.users.delete", "n8n.project-members.remove", "n8n.users.delete",
	"nextcloud.calendar.calendars.unshare", "nextcloud.contacts.address-books.unshare",
	"nextcloud.deck.acl.remove", "nextcloud.shares.shares.delete", "penpot.members.remove",
	"twenty-crm.roles.delete",
	"aws.iam.attached-policy.detach-from-group", "aws.iam.attached-policy.detach-from-role",
	"aws.iam.attached-policy.detach-from-user", "aws.route53.vpc-association-authorization.delete",
	"github.projects.unlink-team",
}

// rightsLikeID matches the IDs of changing tools that look as if they touched rights.
var rightsLikeID = regexp.MustCompile(`collaborator|member|permission|binding|role|invit|grant|authori[sz]|` +
	`capabilit|[.-](acl|access)\.|accesses\.|admins\.|users?\.|[.-]teams?\.|team-repositories|[.-]shares?($|\.)|unshare`)

// rightsExceptions are the changing tools matching rightsLikeID that may be offered by an effect, each with why.
var rightsExceptions = map[string]string{
	"forge.admin-users.update":                    "cannot set administrator rights",
	"forge.org-public-members.conceal":            "visibility of a membership, not a right",
	"forge.org-public-members.publicize":          "visibility of a membership, not a right",
	"forgejo.admin-quota-group-users.add":         "storage quota, not a right",
	"forgejo.admin-quota-group-users.remove":      "storage quota, not a right",
	"google.business-profile.invitations.decline": "declines an invitation to the own account",
	"infomaniak.chat.channel-members.add":         "channel membership, not a right on the account",
	"make.teams.create":                           "creates an empty team and gives nobody a right",
	"make.teams.update":                           "renames a team",
	"matomo.users.logout":                         "ends sessions and changes no right",
	"nextcloud.shares.incoming-shares.accept":     "accepts a share offered to the own account",
	"penpot.libraries.share":                      "shares a design library, not a right on an account",
	"telegram.chats.set-permissions":              "Telegram member rights, not rights on an account",
	"telegram.members.set-admin-title":            "a label of a Telegram administrator, not a right",
	"telegram.members.set-tag":                    "a label of a Telegram member, not a right",
	"telegram.members.unban":                      "Telegram member rights, not rights on an account",
}

func expandRightsIDs(ids []string) []string {
	var out []string
	for _, id := range ids {
		out = append(out, rightsIDsOf(id)...)
	}
	return out
}

func rightsIDsOf(id string) []string {
	for prefix, products := range rightsProducts {
		if rest, ok := strings.CutPrefix(id, prefix); ok {
			return []string{products[0] + rest, products[1] + rest}
		}
	}
	return []string{id}
}

// A tool that gives, changes, or takes away rights is offered by no effect, only by a tools list that names it,
// and no profile holds it. One that takes rights away is a delete.
func TestRightsToolsNeedTheToolsList(t *testing.T) {
	reg := defaultRegistry()
	revoking := expandRightsIDs(rightsRevokingTools)
	for _, id := range append(expandRightsIDs(rightsGivingTools), revoking...) {
		d, _, ok := reg.Lookup(id)
		if !ok {
			t.Errorf("%s is not registered", id)
			continue
		}
		if slices.Contains(revoking, id) && d.Risk.Effect != capability.EffectDelete {
			t.Errorf("%s effect = %s, want delete", id, d.Risk.Effect)
		}
		assertOnlyListed(t, reg, d)
	}
}

func assertOnlyListed(t *testing.T, reg *capability.Registry, d capability.Descriptor) {
	t.Helper()
	tool := config.ToolMetadata{ID: d.ID, Effect: config.Effect(d.Risk.Effect),
		RequiresToolAllowList: d.RequiresToolAllowList}
	if connectionOffers(config.Connection{Effects: config.Effects()}, d.Provider, tool) {
		t.Errorf("%s is offered by effects alone", d.ID)
	}
	if !connectionOffers(config.Connection{Tools: []string{d.ID}}, d.Provider, tool) {
		t.Errorf("%s is not offered by a tools list that names it", d.ID)
	}
	metadata, _ := reg.ProviderMetadata(d.Provider)
	for _, profile := range metadata.Profiles {
		if slices.Contains(profile.Tools, d.ID) {
			t.Errorf("profile %s holds %s", profile.ID, d.ID)
		}
	}
}

// A new changing tool that looks as if it touched rights needs the tools list or a reason in rightsExceptions.
func TestNoRightsToolIsOfferedByEffectsUnnoticed(t *testing.T) {
	exceptions := map[string]bool{}
	for id := range rightsExceptions {
		for _, expanded := range rightsIDsOf(id) {
			exceptions[expanded] = true
		}
	}
	for _, d := range defaultRegistry().All() {
		if d.Risk.Effect == capability.EffectRead || d.RequiresToolAllowList || !rightsLikeID.MatchString(d.ID) {
			continue
		}
		if !exceptions[d.ID] {
			t.Errorf("%s (%s) is offered by its effect: require the tools list or add an exception", d.ID,
				d.Risk.Effect)
		}
		delete(exceptions, d.ID)
	}
	for id := range exceptions {
		t.Errorf("the exception %s matches no tool offered by its effect", id)
	}
}

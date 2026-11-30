package github

import (
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// toolGroups are the subject areas GitHub's tools are sorted into for display.
var toolGroups = []config.ToolGroup{
	{ID: "issues", Title: "Issues", Description: "Issues, comments, reactions, labels, milestones, types, fields, dependencies, sub-issues, events and timelines, assignees, and Copilot assignments"},
	{ID: "pull-requests", Title: "Pull requests", Description: "Pull requests with their files, commits, checks, check runs and suites, reviews, review threads, reviewers, auto-merge, and Copilot reviews"},
	{ID: "projects", Title: "Projects", Description: "Projects with their items, drafts, fields, views, status updates, iterations, templates, and access"},
	{ID: "actions", Title: "Actions", Description: "Workflows, runs, jobs, logs, artifacts, caches, Actions variables, Actions secrets, Dependabot secrets, workflow and Actions permissions, selected actions, fork approval, retention, access, and OIDC subject claim, self-hosted runners and their labels, environments with their deployment branch policies and protection rules, deployments with their statuses, and the approval gates of fork runs and pending deployments"},
	{ID: "code", Title: "Code", Description: "Repository contents, files, trees, branches, merges, tags, commits, comparisons, commit comments, and blame"},
	{ID: "repositories", Title: "Repositories", Description: "Repositories, their languages, contributors, statistics, activity feed, community profiles, custom properties, merge settings, rulesets, autolinks, webhooks and their deliveries, branch protection and rules, collaborators, deploy keys, GitHub Pages sites with their builds and health check, repository invitations, subscriptions, and stars"},
	{ID: "releases", Title: "Releases", Description: "Releases and their assets"},
	{ID: "security", Title: "Security", Description: "Code scanning, Dependabot, and secret scanning alerts, code quality findings, security advisories, the security switches of a repository with its code scanning default setup, and the dependency changes between two refs with dependency snapshots, the code security configurations of an organization, and the private registries Dependabot uses in an organization"},
	{ID: "discussions", Title: "Discussions", Description: "Discussions, their categories, and their comments"},
	{ID: "gists", Title: "Gists", Description: "Gists, their files, comments, revisions, forks, and stars"},
	{ID: "notifications", Title: "Notifications", Description: "Notification threads and thread subscriptions"},
	{ID: "packages", Title: "Packages", Description: "GitHub Packages of a user or an organization and their versions"},
	{ID: "accounts", Title: "Accounts", Description: "Users, organizations with their settings, members, roles, outside collaborators, and invitations, teams with their members, memberships, and repositories, interaction limits of a repository, an organization, or the account, the authenticated account with its followers, followed accounts, blocked users, and profile, and its rate limit, GitHub's meta information, license, .gitignore, and code of conduct templates, emojis, and Markdown rendering"},
	{ID: "organization-admin", Title: "Organization administration", Description: "Administration of an account or organization: billing usage, cost, and budget reports, and the GitHub Apps installed in an organization with the removal of a repository from an installation, the audit log of an organization, and the hosted compute network configurations with their network settings"},
}

// groupBySegment maps the resource segment of a tool ID (github.<segment>.<action>) to its group. Segments
// starting with "project" or "pull-request" are grouped by prefix, see groupOf.
var groupBySegment = map[string]string{
	"issues": "issues", "comments": "issues", "reactions": "issues", "labels": "issues",
	"milestones": "issues", "issue-types": "issues", "issue-fields": "issues", "issue-dependencies": "issues",
	"sub-issues": "issues", "issue-events": "issues", "issue-timeline": "issues", "assignees": "issues",
	"copilot-assignments": "issues",
	"copilot-reviews":     "pull-requests", "check-runs": "pull-requests", "check-annotations": "pull-requests",
	"check-suites": "pull-requests", "check-suite-runs": "pull-requests", "commit-checks": "pull-requests", "commit-statuses": "pull-requests",
	"workflows": "actions", "workflow-runs": "actions", "workflow-jobs": "actions", "workflow-run-logs": "actions",
	"workflow-run-attempts": "actions", "workflow-run-approvals": "actions",
	"workflow-artifacts": "actions", "workflow-files": "actions", "workflow-permissions": "actions",
	"actions-permissions": "actions", "actions-selected": "actions", "actions-fork-approval": "actions",
	"actions-retention": "actions", "actions-access": "actions", "actions-oidc": "actions", "actions-oidc-properties": "actions", "runners": "actions", "runner-labels": "actions", "runner-groups": "actions", "hosted-runners": "actions", "action-variables": "actions", "action-secrets": "actions", "action-secret-repositories": "actions", "dependabot-secrets": "actions", "dependabot-secret-repositories": "actions", "action-caches": "actions",
	"action-cache-usage": "actions", "environments": "actions",
	"deployment-branch-policies": "actions", "deployment-protection-rules": "actions", "deployments": "actions",
	"deployment-statuses": "actions", "pending-deployments": "actions",
	"contents": "code", "files": "code", "branches": "code", "commits": "code", "trees": "code",
	"blame": "code", "code": "code", "tags": "code", "merges": "code", "compare": "code", "commit-branches": "code",
	"commit-pulls": "code", "commit-comments": "code",
	"repositories": "repositories", "custom-properties": "repositories", "rulesets": "repositories", "webhooks": "repositories", "webhook-deliveries": "repositories", "autolinks": "repositories",
	"branch-protection": "repositories", "branch-rules": "repositories",
	"collaborators": "repositories", "languages": "repositories", "contributors": "repositories",
	"community-profile": "repositories", "stats-contributors": "repositories", "stats-commit-activity": "repositories",
	"stats-code-frequency": "repositories", "stats-participation": "repositories", "stats-punch-card": "repositories", "activity": "repositories", "repository-settings": "repositories", "pages": "repositories", "pages-builds": "repositories", "pages-health": "repositories", "repository-topics": "repositories", "repository-subscriptions": "repositories", "stars": "repositories", "deploy-keys": "repositories", "repository-invitations": "repositories",
	"releases": "releases", "release-assets": "releases", "release-notes": "releases",
	"code-scanning-alerts": "security", "dependabot-alerts": "security", "secret-scanning-alerts": "security",
	"code-scanning-alert-instances": "security", "code-scanning-analyses": "security", "secret-scanning-locations": "security",
	"code-quality-findings": "security", "global-advisories": "security", "organization-advisories": "security",
	"repository-advisories": "security", "security-settings": "security", "code-scanning-setup": "security",
	"dependency-review": "security", "dependency-snapshots": "security",
	"code-security-configurations": "security", "code-security-defaults": "security",
	"code-security-configuration-repositories": "security", "private-registries": "security",
	"discussions": "discussions", "discussion-categories": "discussions", "discussion-comments": "discussions",
	"gists": "gists", "gist-comments": "gists", "gist-commits": "gists", "gist-forks": "gists",
	"gist-stars":    "gists",
	"notifications": "notifications", "thread-subscriptions": "notifications",
	"accounts": "accounts", "followers": "accounts", "following": "accounts", "blocks": "accounts", "profile": "accounts", "users": "accounts", "organizations": "accounts", "teams": "accounts",
	"organization-members": "accounts", "organization-roles": "accounts", "outside-collaborators": "accounts",
	"organization-invitations": "accounts", "interaction-limits": "accounts", "team-members": "accounts", "team-memberships": "accounts", "team-repositories": "accounts", "rate-limit": "accounts", "meta": "accounts", "licenses": "accounts",
	"gitignore-templates": "accounts", "codes-of-conduct": "accounts", "emojis": "accounts", "markdown": "accounts",
	"packages": "packages", "package-versions": "packages",
	"traffic-views": "repositories", "traffic-clones": "repositories",
	"traffic-paths": "repositories", "traffic-referrers": "repositories",
	"billing-usage": "organization-admin", "billing-usage-summary": "organization-admin",
	"billing-premium-requests": "organization-admin", "billing-ai-credits": "organization-admin",
	"billing-budgets": "organization-admin", "app-installations": "organization-admin", "apps": "organization-admin",
	"audit-log": "organization-admin", "app-installation-repositories": "organization-admin",
	"network-configurations": "organization-admin", "network-settings": "organization-admin",
}

// groupOf returns the group of a GitHub tool ID, or "" for an ID outside every group.
func groupOf(id string) string {
	parts := strings.Split(id, ".")
	if len(parts) < 3 {
		return ""
	}
	segment := parts[1]
	switch {
	case strings.HasPrefix(segment, "pull-request"):
		return "pull-requests"
	case strings.HasPrefix(segment, "project"):
		return "projects"
	}
	return groupBySegment[segment]
}

func withGroup(d capability.Descriptor) capability.Descriptor {
	d.Group = groupOf(d.ID)
	return d
}

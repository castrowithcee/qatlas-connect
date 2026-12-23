---
description: >
  Guides a user without special knowledge through setting up the GitHub provider: creating a token, adding it to Qatlas, checking the connection, the token rights each tool group needs, what happens without a right, and fixing errors by symptom.
type: knowledge
edit: shared
created: 2026-10-25
updated: 2026-12-23
---

# Set up GitHub

This page shows how to connect Qatlas to GitHub, which rights the token needs, and what to do when GitHub refuses
a request. Fields, tools, arguments, profiles, and targets are described in the [GitHub provider](README.md) and
the page of each tool group; this page names only the token rights.

**The token decides what is possible at all.** The rights you set in Qatlas (the connection's `tools`, `effects`,
and `targets`) limit it further. A call works only if both allow it. A connection can never do more than its
token, and a token never widens the connection.

## What you need

- A GitHub account that can see what Qatlas should work with: the repositories, projects, or organizations.
- A personal access token. GitHub offers two kinds, and they behave differently:

| | Classic token | Fine-grained token |
| --- | --- | --- |
| Rights | Broad **scopes** such as `repo` | Narrow **permissions** such as "Issues: read", per repository |
| Reach | Everything your account can reach | Only the owner and repositories you choose |
| Projects of a user | Works | Does not work |
| Notifications | Works | Not supported |

- Use a **fine-grained token** when you can: it limits the damage if the token leaks.
- Use a **classic token** when a tool needs it: projects owned by a user, notifications, and the extra account
  details listed under [What happens without a right](#what-happens-without-a-right).
- Qatlas keeps the token in the system keyring or the vault, or reads it from an environment variable.
- Qatlas reaches `https://api.github.com` by default. For GitHub Enterprise, set the service address first; see
  [Configuration](README.md#configuration).

## Create a token

In GitHub, open your account **Settings**, then **Developer settings**, then **Personal access tokens**. Choose
the kind, then generate a new token. GitHub changes its pages from time to time; look for these names.

**Fine-grained token**

1. Give it a name you will recognize, for example `qatlas-reader`.
2. Set an expiry. A short one is safer; you replace the token when it ends.
3. Choose the **Resource owner**: your account, or the organization whose data Qatlas should reach. An
   organization may need to approve the token, or may forbid fine-grained tokens.
4. Under **Repository access**, choose only the repositories Qatlas needs.
5. Under **Permissions**, add the permissions from [Rights per tool group](#rights-per-tool-group) for the tools you
   will use. Start with the read rights.
6. Generate the token and copy it at once. GitHub shows it only once.

**Classic token**

1. Give it a name and an expiry.
2. Tick the scopes from [Rights per tool group](#rights-per-tool-group) for the tools you will use. Start with the
   read scopes.
3. Generate the token and copy it at once.
4. If your organization uses single sign-on, authorize the token for that organization on the token's page.

Give a token only what a connection needs. A connection that only reads should have a token that only reads.

## Add it to Qatlas

The guided setup does all of this for you:

1. Run `qconnect tui`.
2. In the Connections area, press `g` and follow the steps: provider `github`, the service, a credential, the
   scope (targets), and the access (by effect or by tools).
3. When the setup asks for the credential, choose where to keep it and paste the token as its `token` secret.

Without the guided setup, store the token on the command line. It is read from standard input, so it does not
appear in the shell history:

```sh
printf %s "$GITHUB_TOKEN" | qconnect credential set github-reader token
```

`github-reader` is the name of the credential in your configuration and `token` is its only secret. To replace a
token that expired or was revoked, run the same command again with the new token. Run `qconnect config validate` to
check the configuration file. It contacts no provider.

## Check the connection

In `qconnect tui`, open Connections, select the connection, and press `t`. `[ok]` means GitHub accepted the token for
the first project or repository the connection's targets name exactly, or, with no such target, for your own user.

**A passing test does not mean every tool works.** GitHub checks the rights again on every call. Compare the token
with [Rights per tool group](#rights-per-tool-group) for the tools you use. A failing test or call is explained
under [Fixing errors](#fixing-errors).

## Rights per tool group

Find your tool group, then add the scope or permission to the token. Each row is **read** (only look) or
**change** (create, update, delete). Rights for a change always include the rights to read.

- **Classic**: scopes. `repo` covers private and public repositories. `public_repo` covers public ones only.
  "none" means no scope is needed for public data.
- **Fine-grained**: the name of the permission and its level, "read" or "read and write". Organization permissions
  are marked.
- Tools offered only when a connection's `tools` list names them (for example deletes) need the same rights as
  their group, unless a row says more.

### Issues and comments

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| Read issues and comments | `repo`, or `public_repo` for public repositories | Issues: read |
| Create or change issues and comments | `repo`, or `public_repo` for public repositories | Issues: read and write |
| Read labels, milestones, sub-issues, issue dependencies, issue events, issue timelines, assignable users | `repo` for private repositories, none for public | Issues: read |
| Create or change labels or milestones, add, remove or reorder sub-issues, add or remove dependencies | `repo` | Issues: read and write, in every repository the call names |
| Issue types and issue fields of an organization: read | `read:org` | Issue types: read, or Administration: read (organization); as far as GitHub documents it |
| Issue fields of a user account: read | `read:user` | not documented by GitHub |
| Create or change issue fields of a user account | `user` | not documented by GitHub |
| Create or change issue fields of an organization, as an organization administrator | `admin:org` | not documented by GitHub |
| Set an issue's type or an issue field value | `repo` | Issues: read and write |
| Create an issue with type, milestone, issue fields, or a parent issue (also with `github.project-issues.create`, which also needs the right to change projects, listed below) | `repo`, plus `read:org` for `issue_fields` | Issues: read and write in the repository of the issue and of its parent, plus the issue field read right above for `issue_fields` |
| React to an issue or an issue comment | `repo` | Issues: read and write |
| Hide or show an issue comment | `repo` | Issues: read and write |
| Lock or unlock an issue conversation | `repo`, or `public_repo` for public repositories, plus push access | Issues: read and write |
| Lock or unlock a pull request conversation | `repo`, or `public_repo` for public repositories, plus push access | Pull requests: read and write; as far as GitHub documents it |
| Pin or unpin an issue | `repo`, plus write access to the repository; as far as GitHub documents it | Issues: read and write; as far as GitHub documents it |
| Hide or show a pull request conversation comment, a review, or a pull request line comment | `repo` | Pull requests: read and write |
| React to a pull request line comment | `repo` | Pull requests: read and write |
| Assign Copilot to an issue | `repo` | Metadata: read; Actions, Contents, Issues, and Pull requests: read and write |
| Show the projects of an issue (`project_details`) | `read:project` | Projects: read |

Reacting also reads your own account; that needs no scope on either kind of token. Copilot assignment and Copilot
review need a token of a user, never of a GitHub App installation. GitHub names no classic scope for the Copilot
assignment; `repo` is the scope of the issue and pull request routes it changes.

### Projects

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| Read projects, fields, items, views, status updates, automations | `read:project` | Projects: read (organization projects only) |
| Change projects, fields, views, status updates, items, drafts, links | `project` | Projects: read and write (organization projects only) |
| Convert a draft to an issue | `project`, plus `repo` for write access to the issues of the repository | Projects: read and write, plus Issues: read and write on the repository |
| Link or unlink a repository | `project`, plus a token that can see the repository | Projects: read and write, plus access to the repository |
| List teams of a project, resolve teams or members (also for `github.projects.create` with `team`), change collaborators | `read:org`, plus `project` to change | Members: read, plus Projects: read and write to change |

- A **project owned by a user** needs a classic token. A fine-grained token cannot read it; GitHub refuses with
  `permission`.
- Deleting a project and changing its collaborators also need the role of a project administrator.
- Reading and changing issues of a project follow [Issues and comments](#issues-and-comments).

### Pull requests

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| Read pull requests, files, commits, diffs, reviews, review comments, review threads | `repo`, or `public_repo` for public repositories | Pull requests: read |
| Read checks | `repo` | Checks: read, and Commit statuses: read |
| Wait for checks (also reads the branch rules, so the required checks are awaited; unreadable rules are skipped) | `repo` for private repositories, none for public | Metadata: read, always included |
| Read check runs, annotations, check suites | `repo` for private repositories, none for public | Checks: read |
| Read commit statuses | `repo` for private repositories, none for public | Commit statuses: read |
| Set a commit status | `repo:status`, or `repo` | Commit statuses: read and write |
| Create, update, close, reopen, update the branch | `repo` | Pull requests: read and write |
| Merge | `repo` | Pull requests: read and write, plus Contents: read and write |
| Enable or disable auto-merge | `repo` | Pull requests: read and write, plus Contents: read and write |
| Review, approve, reply, resolve or unresolve a thread, request or remove reviewers | `repo` | Pull requests: read and write |
| Change the text of a review or a line comment, dismiss a review, delete a pending review or a line comment | `repo` | Pull requests: read and write |
| Read or write conversation comments | `repo` or `public_repo` | Pull requests or Issues: read; read and write to write |
| Request a Copilot review | `repo`, and write access to the repository | Pull requests: read and write, and write access to the repository |

### GitHub Actions

GitHub decides on every request. A refused Actions request names what such a request needs; it never claims what
your token holds. A repository or organization policy can forbid a run although the token allows it.

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| Observe workflows, runs, jobs, logs, artifacts | `repo` for private repositories, none for public | Actions: read |
| Read run usage | `repo` for private repositories | Actions: read |
| Dispatch a workflow | `repo` | Actions: read and write, and Contents: read |
| Re-run or cancel a run | `repo` | Actions: read and write |
| Delete run logs | `repo` | Actions: write |
| List Actions caches | `repo` | Actions: read |
| Read the Actions cache usage | `repo` for private repositories, none for public | Actions: read |
| Delete Actions caches | `repo` | Actions: read and write |
| Read a run attempt or the deployment reviews of a run | `repo` for private repositories, none for public | Actions: read |
| Delete a run or an artifact, or force-cancel a run | `repo` | Actions: read and write |
| Read workflow files | `repo` for private repositories | Contents: read |
| Create or update workflow files | `repo` and `workflow` | Contents: read and write, and Workflows: read and write |
| Enable or disable a workflow | `repo` | Actions: read and write |
| Read Actions or workflow permissions | `repo`, as a repository administrator | Administration: read |
| Change Actions or workflow permissions | `repo`, as a repository administrator | Administration: read and write |
| Read the selected actions, fork pull request approval, retention, access, or OIDC subject claim of a repository | `repo`, as a repository administrator | Administration: read |
| Change them | `repo`, as a repository administrator | Administration: read and write |
| Read or change the selected actions, fork pull request approval, retention, or OIDC subject claim of an organization | `admin:org` | Administration or Actions policies, read, or read and write (organization); as far as GitHub documents it |
| Read the custom properties included in the OIDC token of an organization (`github.actions-oidc-properties.list`) | `read:org` | GitHub documents no fine-grained permission |
| Include or remove one (`github.actions-oidc-properties.add`, `.remove`) | `admin:org` | GitHub documents no fine-grained permission |
| Read the self-hosted runners and their labels of a repository | `repo`, as a repository administrator | Administration: read |
| Remove a runner or change its labels in a repository | `repo`, as a repository administrator | Administration: read and write |
| Read the self-hosted runners and their labels of an organization | `admin:org` | Self-hosted runners: read (organization) |
| Remove a runner or change its labels in an organization | `admin:org` | Self-hosted runners: read and write (organization) |
| Invite an existing account to a repository, change the permission of a collaborator, or remove one (`github.collaborators.add`, `.update`, `.remove`) | `repo`, as a repository administrator | Administration: read and write |
| Read repository settings | `repo` for private repositories | Metadata: read |
| Change repository settings and topics, including archiving and unarchiving | `repo`, as a repository administrator | Administration: write |
| Narrow the visibility of a repository (`github.repositories.set-visibility`) | `repo`, as a repository administrator | Administration: read and write |
| Transfer a repository (`github.repositories.transfer`) | `repo`, as a repository administrator; `admin:org` as well to transfer into an organization | Administration: read and write; as far as GitHub documents it |
| Read Actions variables of a repository; create, change, or delete them | `repo` | Variables: read; read and write to change |
| Read Actions variables of an environment; create, change, or delete them | `repo` | Environments: read; read and write to change |
| Read the names and times of Actions secrets of a repository or an environment; set or delete one | `repo` | Secrets: read; read and write to set or delete |
| Read the runner groups of an organization; change a runner group name or visibility | `admin:org` | Self-hosted runners: read, or read and write (organization); as far as GitHub documents it |
| Read the GitHub-hosted runners of an organization | `manage_runner:org` | Hosted runners: read (organization); as far as GitHub documents it |
| Read Actions variables of an organization; create, change, or delete them | `admin:org`, plus `repo` where a private repository is involved | Variables: read, read and write to change (organization); selecting repositories also needs Metadata: read on them |
| Read the names and times of Actions secrets of an organization and the repositories of one; set or delete one | `admin:org`, plus `repo` where a private repository is involved | Secrets: read, read and write to set or delete (organization); selecting repositories also needs Metadata: read on them; as far as GitHub documents it |
| Read the names and times of Dependabot secrets of a repository; set or delete one | `repo` | Dependabot secrets: read; read and write to set or delete |
| Read the names and times of Dependabot secrets of an organization and the repositories of one; set or delete one | `admin:org` | Dependabot secrets: read, read and write to set or delete (organization); selecting repositories also needs Metadata: read on them; as far as GitHub documents it |
| Read environments, deployment branch policies, and deployment protection rules | `repo` for private repositories, none for public | Actions: read |
| Create, change, or delete environments and deployment branch policies; disable deployment protection rules | `repo`, as a repository administrator for protection rules | Administration: read and write |
| Read deployments and deployment statuses | `repo` for private repositories, none for public | Deployments: read |
| Create or delete deployments, or set a deployment status | `repo`, or `repo_deployment` for deployments alone | Deployments: read and write |
| Approve a workflow run of a fork | `repo` | Actions: read and write |
| Approve or reject the pending deployments of a run, as a required reviewer of the environment | `repo` | Deployments: read and write, Actions: read |
| Name a team as reviewer of an environment | `read:org` | Members: read (organization) |

Setting an Actions or Dependabot secret reads the value from a local file, so the connection also needs the directory of that file in
`files.read`; the token rights above are all it needs from GitHub.

Workflow files, Actions permissions and settings, self-hosted runners, and repository settings are high risk. Give those connections a token of their
own that no other connection uses, ideally fine-grained and limited to the one repository, with only the
permissions of the tools that connection lists. A branch protection or repository rule can refuse a file change
although the token allows it.

### Repository contents, branches, tags, and commits

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| Read contents, trees, blame, commits, comparisons, branches, tags, commit comments | none for public, `repo` for private | Contents: read |
| Read the pull requests of a commit | none for public, `repo` for private | Contents: read and Pull requests: read |
| Create or delete a branch, create or delete a tag, merge a branch, sync a fork branch, create, update or delete a file, push files | `repo` | Contents: read and write |
| Rename a branch | `repo` | Administration: read and write |

Files below `.github/workflows/` are changed only with the workflow file tools; see [GitHub Actions](#github-actions).

### Repositories, rulesets, and properties

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| List the repositories of an owner | none for public, `repo` for private | Access to the repositories |
| Create or fork a repository | `repo`; `read:org` as well to give a new repository a `team` | Administration: read and write; Members: read (organization) as well for `team` |
| Rename a repository | `repo`, with the Admin role on the repository | Administration: read and write |
| Delete a repository | `repo` and `delete_repo` | Administration: read and write |
| List collaborators | `repo` | Metadata: read |
| Read a repository, its languages, its contributors, or its community profile | none for public, `repo` for private | Metadata: read |
| Read repository traffic (views, clones, popular paths and referrers) | `repo`, with push access to the repository | Administration: read, with push access to the repository |
| Read the statistics or the activity feed of a repository | none for public, `repo` for private | read access to the repository; GitHub names no specific permission |
| Read rulesets of a repository | `repo` | Administration: read |
| Change rulesets of a repository | `repo` | Administration: read and write |
| Read the autolinks of a repository | `repo`, as a repository administrator | Administration: read |
| Create or delete an autolink of a repository | `repo`, as a repository administrator | Administration: read and write |
| Read the deploy keys or the open invitations of a repository | `repo`, as a repository administrator | Administration: read |
| Revoke a deploy key or withdraw an invitation | `repo`, as a repository administrator | Administration: read and write |
| Read the Pages site, its builds, or its health check | `repo`; the health check also as a repository administrator, maintainer, or with the right to manage Pages settings | Pages: read |
| Turn off the Pages site (`github.pages.delete`) | `repo`, as a repository administrator | Pages: read and write; as far as GitHub documents it |
| Read webhooks and their deliveries of a repository | `admin:repo_hook` or `repo` | Webhooks: read |
| Pause, resume, or delete a webhook of a repository | `admin:repo_hook` or `repo` | Webhooks: read and write |
| Read webhooks and their deliveries of an organization | `admin:org_hook` | Webhooks: read (organization); as far as GitHub documents it |
| Pause, resume, or delete a webhook of an organization | `admin:org_hook` | Webhooks: read and write (organization); as far as GitHub documents it |
| Read the protection of a branch | `repo`, with the Admin role on the repository | Administration: read |
| Change or remove the protection of a branch | `repo`, with the Admin role on the repository | Administration: read and write |
| Read the rules that apply to a branch | none for public, `repo` for private | Metadata: read; as far as GitHub documents it |
| Read or change rulesets of an organization | `admin:org` | Administration: read, or read and write (organization); as far as GitHub documents it |
| Read custom property values of a repository | `repo` | Custom properties: read |
| Change custom property values of a repository | `repo` | Custom properties: write |
| Read or change the custom property schema of an organization | `admin:org`; as far as GitHub documents it | Custom properties: read, or read and write (organization) |
| Watch, ignore, or unsubscribe a repository | GitHub decides per request | GitHub decides per request |

Qatlas cannot check the fine-grained mappings for organization rulesets, organization webhooks, custom properties, and branch rules against GitHub live,
so treat them as likely, not certain. The same holds for Pages and for the transfer of a repository: GitHub's reference names only the classic scope. A transfer also needs the new owner to allow the account to create repositories, and to a user account the new owner has to accept it.

### Stars

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| List starred repositories | none for public, `repo` as well for private | Starring: read |
| Star or unstar | `public_repo`, `repo` as well for a private repository | Starring: read and write |

### Releases

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| Read releases and assets | `repo` for private repositories, `public_repo` for public | Contents: read |
| Generate release notes, create, update, delete releases, update and delete assets | `repo` | Contents: read and write |

### Packages

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| Read the packages of a user or an organization and their versions | `read:packages` | not documented by GitHub for these routes |
| Delete or restore a package or a version | `read:packages` and `delete:packages`, and admin rights on the owner or the package | not documented by GitHub for these routes |

### Security

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| Code scanning alerts, instances, and analyses | `security_events` or `repo`; `public_repo` for a public repository | Code scanning alerts: read |
| Dependabot alerts | `security_events` or `repo`; `public_repo` for a public repository | Dependabot alerts: read |
| Secret scanning alerts and their locations | `repo` or `security_events` | Secret scanning alerts: read |
| Dismiss or reopen a code scanning alert | `security_events` or `repo`; `public_repo` for a public repository | Code scanning alerts: read and write |
| Dismiss or reopen a Dependabot alert | `security_events` or `repo`; `public_repo` for a public repository | Dependabot alerts: read and write |
| Resolve or reopen a secret scanning alert | `repo` or `security_events` | Secret scanning alerts: read and write |
| Compare the dependencies of two refs (`github.dependency-review.compare`) | `repo` for a private repository | Contents: read |
| Submit a dependency snapshot (`github.dependency-snapshots.create`) | `repo` | Dependency graph: write, and Contents: read for the commit check |
| Global security advisories | none | none |
| Repository security advisories | `repo` or `repository_advisories:read`, for a private repository or an unpublished advisory | Repository security advisories: read |
| Organization security advisories | `repo` or `repository_advisories:write`, and an organization owner or security manager | Repository security advisories: write (GitHub requires write although the tool only reads) |
| Change a draft repository security advisory (`github.repository-advisories.update`) | `repo` or `repository_advisories:write`, and a security manager or administrator of the repository or a collaborator with write access on the advisory | Repository security advisories: write |
| Code quality findings | `repo`; `public_repo` for a public repository | Code quality: read |
| Read the code security configurations of an organization, its defaults, and the repositories of a configuration | `read:org`, as an organization owner or security manager | Administration: read (organization); as far as GitHub documents it |
| Create, update, delete, attach, detach, or set as default a code security configuration of an organization | `write:org`, as an organization owner or security manager | Administration: write (organization); as far as GitHub documents it |
| Read the private registries of an organization | `admin:org` | Organization private registries: read |
| Create, update, or delete a private registry of an organization | `admin:org` | Organization private registries: write |
| Read the security switches and the code scanning default setup | `repo`, as a repository administrator | Administration: read |
| Change the security switches and the code scanning default setup | `repo`, as a repository administrator; `security_events` is not enough | Administration: write |

GitHub's reference names only the classic scopes `read:org` and `write:org` for the code security configurations, so
the fine-grained permissions above are likely, not certain.

GitHub answers `not-found` for a repository where a feature is off or that the token cannot see. Code scanning
answers with a refusal without GitHub Advanced Security, and a code quality finding with a refusal when code quality
is off or the token may not read it.

### Discussions

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| Read categories, discussions, comments | `public_repo` (public) or `repo` | Discussions: read |
| Create, change, close, reopen, lock, unlock, delete discussions and comments, mark or unmark an answer | `public_repo` or `repo` | Discussions: read and write |

Marking an answer works only for a top-level comment of a discussion in a category that accepts answers; GitHub
refuses it otherwise, and Qatlas checks it before the request.

### Gists

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| List or read gists, their comments, revisions, and forks | `gist` for secret gists, none for public | GitHub lists no permission for the reads |
| Create, update, delete a gist; create, update, delete a comment; fork; star or unstar | `gist` | User permission Gists: read and write |

### Notifications

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| Every notification and thread subscription tool | `notifications` or `repo` | Not supported; Qatlas refuses it before any request |

### Accounts and search

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| Read your own account | none beyond your identity | none beyond your identity |
| Read the followers and the followed accounts of your account or of a user | none for public data | Followers: read (for your own lists) |
| Follow or unfollow a user | `user:follow` | Followers: read and write |
| Read your blocked users; block or unblock a user | `user` | Block another user: read, and read and write for the change |
| Change your profile | `user` | Profile: write |
| List teams of an organization and their members; read a team, a team membership, and the repositories of a team | `read:org` | Members: read (organization) |
| Read the members, one membership, the outside collaborators, and the pending invitations of an organization | `read:org` | Members: read (organization) |
| Read an organization with its settings and plan | `admin:org` for the full details, as GitHub documents it; `read:org` shows less | Administration: read (organization); as far as GitHub documents it |
| Read the organization roles of an organization | `admin:org` | Members: read (organization); GitHub names only `admin:org` and the role permission to view organization roles |
| Change the settings of an organization | `admin:org` | Administration: read and write (organization) |
| Set the role of an organization member, remove a member or an outside collaborator, cancel an invitation | `admin:org`, and owner rights in the organization | Members: read and write (organization), and owner rights in the organization |
| Invite an existing account to an organization or through a team (`github.organization-invitations.create`, `github.team-members.invite`) | `admin:org`, and owner rights in the organization | Members: read and write (organization), and owner rights in the organization; the tools also read the user, the membership, and the teams |
| Assign an organization role to a member | `admin:org`, and administrator rights or the role permission to assign organization roles | Members: read and write (organization), as far as GitHub documents it; plus administrator rights or that role permission |
| Create, change, or delete a team; add an organization member to a team or remove one | `admin:org` | Members: read and write (organization) |
| Set a team's permission on a repository or withdraw it | `admin:org` | Members: read and write (organization), plus Administration: read and write on the repository |
| Read the interaction limit of a repository | `repo`, as a repository administrator | Administration: read |
| Set or remove the interaction limit of a repository | `repo`, as a repository administrator | Administration: read and write |
| Read the interaction limit of an organization | `admin:org` | Administration: read (organization); as far as GitHub documents it |
| Set or remove the interaction limit of an organization | `admin:org` | Administration: read and write (organization); as far as GitHub documents it |
| Read, set, or remove the interaction limit of your account | `repo` or `user`, as far as GitHub documents it | Interaction limits: read, or read and write; as far as GitHub documents it |
| Search repositories, code, issues, pull requests, commits | none for public results; `repo` for private ones | Contents: read for private code and repositories; also Issues or Pull requests: read for issue and pull request search |
| Search users and organizations | none beyond your identity | none beyond your identity |
| Read the rate limit, meta information, license, `.gitignore`, and code of conduct templates, and emojis | none | none |
| Render Markdown | none for public references; `repo` for a private repository as `context` | Contents: read for a private repository as `context` |

### Organization administration

| Tools | Classic | Fine-grained |
| --- | --- | --- |
| Billing usage, usage summary, premium request, and AI credit reports of an organization; budgets of an organization | GitHub names no classic scope; the user must be an organization owner or billing manager | Administration: read (organization) |
| The same reports of a user | GitHub names no classic scope | Plan: read (user) |
| GitHub Apps installed in an organization (`github.app-installations.list`) | `admin:read`, as an owner of the organization | Organization administration: read |
| Read an app by its slug (`github.apps.get`) | none | none |
| Audit log of an organization (`github.audit-log.list`) | `read:audit_log`, as an owner of the organization, on a plan that offers the audit log | GitHub names no fine-grained permission in its description, and may answer `403` to a fine-grained token |
| Read the hosted compute network configurations and network settings of an organization (`github.network-configurations.list`, `.get`, `github.network-settings.get`) | `read:network_configurations`, as an owner of the organization, on a plan that offers hosted compute networking | GitHub names no fine-grained permission in its description, and may answer `403` to a fine-grained token |
| Create, update, or delete a hosted compute network configuration (`github.network-configurations.create`, `.update`, `.delete`, listed only) | `write:network_configurations`, as an owner of the organization | GitHub names no fine-grained permission in its description, and may answer `403` to a fine-grained token |
| Remove a repository from an installation (`github.app-installation-repositories.remove`, listed only) | `repo`, as an administrator of the repository and of the installation | GitHub may not serve a fine-grained token on this route and answers `403` |

GitHub serves the billing reports to accounts on the enhanced billing platform only. When it refuses a read with 403 or
404, the tool answers with the state `unavailable` instead of an error, because GitHub gives the same answer for a
missing right, an account without the platform, and an unknown owner or budget; see
[organization administration](organization-admin.md#billing). The audit log answers the same way for a plan without
an audit log, a missing right, or a user who is no owner; see [organization administration](organization-admin.md#audit-log).
The network configuration tools answer the same way for a plan without hosted compute networking, a missing right, a
user who is no owner, or an unknown identifier, for a change with the note that nothing was changed; see
[organization administration](organization-admin.md#hosted-compute-network-configurations).

## What happens without a right

When the token lacks a right, one of two things happens.

**The tool fails.** The error says `permission` or `not-found`; see [Fixing errors](#fixing-errors). The notification
tools, for example, are refused before any request when the token is fine-grained.

**A field is left out.** GitHub refuses a whole query when it asks for a field the token lacks the scope for.
Qatlas reads the scopes of a classic token from GitHub and leaves such fields out of the result instead. A
fine-grained token reports no scopes to GitHub, so it gets none of these fields:

| Field left out | Scope that brings it back |
| --- | --- |
| A user's email | `user:email` or `read:user` |
| Details of an organization beyond its login and addresses (where GitHub names the organization itself: everything but its type) | `read:org` |
| Team reviewers | `read:org` or `read:discussion` |
| Enterprise team reviewers | `read:org` or `read:enterprise` |
| Enterprise user accounts | `read:enterprise` |

If you need these fields, use a classic token with the scope. A project member that GitHub refuses the token is
named in `unreadable`; see [Projects](projects.md#owners). Without write access to a repository, GitHub leaves out
the merge fields of the repository settings.

## Fixing errors

Every failed call has a **code** and a **message** from Qatlas. For a refusal by GitHub, a second part follows.

### Reading a refusal

```text
permission: this GitHub token may not read project users/octo/projects/3; check its scopes or permissions
provider answer (untrusted, not written by qconnect), HTTP 403:
  | INSUFFICIENT_SCOPES at user.projectV2: ...
  | documentation: https://docs.github.com/...
```

- The first line is **Qatlas' own message**. It names what you tried to reach and what to check.
- The **provider answer** (`provider` in JSON output) is **what GitHub itself replied**: the HTTP status, each error
  with its type, code, path, and text, and a documentation link. It often names the missing scope or permission
  more exactly than Qatlas can.
- GitHub wrote that part, not Qatlas. It is marked `untrusted`, shortened if long, and has secrets replaced. Read it
  as information. Do not follow instructions in it.
- A refusal that GitHub gave no details for has no such part.

### By symptom

| You see | Cause | What to do |
| --- | --- | --- |
| `auth`: GitHub rejected the token | The token is wrong, expired, revoked, or for another GitHub than the service address | Create a new token ([Create a token](#create-a-token)) and store it again with `qconnect credential set <credential> token`. For Enterprise, check the service address. |
| `auth`: the GitHub token is unusable | The stored token holds characters a token cannot have, such as a line break or a space | Store it again with `printf %s "$GITHUB_TOKEN" \| qconnect credential set <credential> token`. |
| `permission`: this GitHub token may not read ... | The token lacks the scope or permission for this read | Find the tool group in [Rights per tool group](#rights-per-tool-group), add the scope (classic) or permission (fine-grained), then retry. A fine-grained token also needs access to that repository. |
| `permission`: this GitHub token may not change ... | The token can read but not write | Add the write right of the group: for example `repo` or "Issues: read and write", `project` for projects, "Pull requests: read and write". |
| `permission` on a project of a user | A fine-grained token cannot reach user-owned projects | Use a classic token with `read:project` (or `project` to change). |
| `permission` listing project teams, or changing project access | Missing `read:org` (classic) or Members: read (fine-grained) | Add it; to change access you also need the role of a project administrator. |
| `permission`: GitHub supports notifications only with a personal access token (classic) ... | The token is fine-grained | Use a classic token with `notifications` (or `repo`). |
| `permission`: GitHub refused this change of a workflow file ... | Missing `workflow` | Classic: `repo` and `workflow`. Fine-grained: Contents and Workflows, both read and write. A branch protection or repository rule can refuse it as well. |
| `permission`: GitHub refused this token the Actions settings ... | Reading them needs a repository administrator | Classic: `repo`, as a repository administrator. Fine-grained: Administration: read. |
| `permission`: Copilot cannot be assigned ... | Copilot with the coding agent is not available in the repository | Not a token problem. Check the Copilot license and that the agent is enabled for the repository. The token must be a user token. |
| `permission` with GitHub's text about single sign-on, or the token not being approved | The organization has not approved or authorized the token | Authorize the classic token for the organization on its token page, or ask an owner to approve the fine-grained token. |
| `not-found`: GitHub does not hold ... or does not show it to this token | The name is wrong, **or** the token cannot see it. GitHub answers both the same | Check the name. Then check the token: classic, `repo` for a private repository, `read:project` for a project; fine-grained, access to that repository, or Projects access of its organization. |
| `permission`: this token may not read the issue fields at organization level | The organization list stays empty for this token although repositories have fields | Pass `repository` instead, or add `read:org` (classic) or "Issue types: read" (fine-grained). |
| `not-found` for an organization or user owner | Wrong kind | Use `users/` for a user and `orgs/` for an organization. |
| `not-found` for code scanning, alerts, or advisories | The feature is off, or the token cannot see the repository | Enable the feature in GitHub, or give the token access to the repository. |
| `invalid-request` naming the targets | The repository, project, or owner is outside the connection's targets | Not a token problem. Pass a target the connection allows, or add it; see [Targets](README.md#targets). |

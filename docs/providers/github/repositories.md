---
description: >
  Describes the GitHub repository tools: the repository list of an owner, the details, languages, contributors, and community profile of one repository, its statistics and activity feed, repository create, fork, rename, delete, visibility narrowing, and transfer, collaborators, deploy keys, repository invitations, repository traffic, GitHub Pages sites with their builds and health check and turning a site off, autolinks, rulesets, existing webhooks and their deliveries, branch protection and branch rules, custom properties, repository settings, starred repositories, and the repository search.
type: knowledge
edit: shared
created: 2026-10-22
updated: 2026-11-15
---

# GitHub repositories

The repository tools of the [GitHub provider](README.md). Every tool takes `repository`, `owner`, or
`organization` as described under [the target of a call](README.md#the-target-of-a-call); a change needs the
confirmation described under [confirmed changes](README.md#confirmed-changes).

## Owners: repositories

`github.repositories.list` lists the repositories the owner owns (`users/LOGIN` or `orgs/LOGIN`), in name
order unless `order_by` says otherwise, archived ones included. A user's repositories are the ones the user
owns, not those the user collaborates on: the tool's purpose fixes that binding, so there is no
`affiliations` or `ownerAffiliations` argument. What the list shows depends on the targets, see
[owner lists](README.md#owner-lists). The token rights are listed under [Repositories, rulesets, and properties](setup.md#repositories-rulesets-and-properties). `privacy` and `visibility`
cannot be combined, as GitHub refuses the pair; every filter binds the cursor.

Each entry carries the members of GitHub's GraphQL repository in the one request a call sends. A list or a
connection is read with its first page, at most 10 entries per repository, together with its total count and
a truncated marker; a page of 100 repositories then asks for 6100 nodes, far below GitHub's limit of 500000.
Connections that have a list of their own (issues, pull requests, releases, collaborators, and the like)
report only their count: a connection GitHub also serves as a list of its own is read with that list. The
`viewer_*` members describe the authenticated user, not the repository.

- **Parent and template:** a repository outside the connection's targets appears only with its identifiers.
- **Owner:** the entry does not repeat the owner, since the object a call names is fixed by the call.
- **Deploy keys:** only their number is reported, since deploy keys are public keys that grant access.
- **Clone token:** `tempCloneToken` is never read, since it grants clone access without a sign-in.
- **Privileged members:** members that can need push or admin rights (collaborators, deploy keys, branch
  protection rules, vulnerability alerts, and the like) are read only with `admin_counts`, since GitHub refuses
  them with an error and a refused member of a non-null type empties the whole repository, which would fail a
  list that works without them. With `admin_counts`, a member refused inside one repository is left out of that
  entry and named in `unreadable`; a refusal of the list itself still fails it.
- **Left out:** deprecated members, rendered variants that repeat a text in another format, and members that
  need a lookup argument.

## Repository details, languages, contributors, and community profile

| Tool | Does |
| --- | --- |
| `github.repositories.get` | reads one repository with every detail GitHub reports |
| `github.languages.get` | reads the languages of a repository with their bytes of code |
| `github.contributors.list` | lists the contributors of a repository with their number of commits |
| `github.community-profile.get` | reads the community profile of a repository |

All four read one repository of the connection through a fixed GitHub route, take `repository` like every other
repository tool, and check it against the targets and exclusions before a secret is read or GitHub is contacted,
without naming it. They write nothing, and names, descriptions, and addresses GitHub reports are untrusted data
that is never fetched. The token rights are listed under
[Repositories, rulesets, and properties](setup.md#repositories-rulesets-and-properties). The setup profiles
`repository-reader` and `repository-writer` select them; the recommended profile stays `read`.

`github.repositories.get` reads GitHub's full repository over REST rather than the GraphQL projection of the
owner list, since REST carries the whole documented object in one request, including the settings, merge
options, `network_count`, `subscribers_count`, custom properties, and the security and analysis status that the
list reads in part. The answer has the members of the [repository object](README.md#result-objects) of the
other tools plus `organization` as an account. `parent`, `source`, and `template_repository` are repositories
the details link to; one outside the connection's targets, or covered by an exclusion, keeps only `id`,
`node_id`, and `full_name`. `description` is cut, `homepage` and every address are never fetched, and `links`
holds the REST and clone addresses by their GitHub names. Left out are `temp_clone_token`, which grants clone
access without a sign-in, and the deprecated `has_downloads` and `use_squash_pr_title_as_default`. GitHub leaves
the merge settings and `security_and_analysis` out for a token without the rights for them; they are absent then.

`github.languages.get` answers `languages`, each with `name` and `bytes`, largest first and by name among equals,
at most 100 with `languages_truncated`. GitHub answers 202 while it still computes the languages: the tool reports
`state` as `computing` with no languages and neither waits nor repeats the request, so call it again later;
otherwise `state` is `ready`.

`github.contributors.list` lists contributors, most commits first as GitHub orders them, with the members of an
account and `contributions`. `anon` adds anonymous contributors, who have no account and carry only `name` and
`email` with `type` `Anonymous`; both are untrusted data. GitHub lists at most 500 contributors and leaves out
the ones beyond. The list pages by GitHub's Link header with a cursor bound to the repository and `anon`, so a
cursor of other filters is refused. `state` is `ready`, `computing` when GitHub answered 202 while it computes the
list, or `empty` when GitHub answered an empty repository with no content; neither state is retried or waited
for, and neither carries contributors or a cursor.

`github.community-profile.get` answers `health_percentage`, `description`, `documentation`, `updated_at`, and
`content_reports_enabled` (which GitHub sends only for a repository of an organization), and `files` with the
community files by role: `code_of_conduct` (`key`, `name`, `url`, `links`), `code_of_conduct_file`, `license`
(`key`, `name`, `spdx_id`, `node_id`, `url`, `links`), `contributing`, `readme`, `issue_template`, and
`pull_request_template`. A file has `url`, the web address, and `links.url`, the REST address; a role without a
file is absent.

## Repository statistics and activity

| Tool | Does |
| --- | --- |
| `github.stats-contributors.get` | reads the commits, additions, and deletions per week of each contributor |
| `github.stats-commit-activity.get` | reads the commits per week and day of the last year |
| `github.stats-code-frequency.get` | reads the lines added and deleted per week |
| `github.stats-participation.get` | reads the commits per week of everyone and of the owner |
| `github.stats-punch-card.get` | reads the commits per day of the week and hour of the day |
| `github.activity.list` | lists the activity feed: pushes, force pushes, branch creations and deletions, and merges |

All six read one repository of the connection through a fixed GitHub route, are checked against the targets and
exclusions before a secret is read or GitHub is contacted, and write nothing. The token rights are listed under
[Repositories, rulesets, and properties](setup.md#repositories-rulesets-and-properties). The setup profiles
`repository-reader` and `repository-writer` select them.

The five statistics tools answer `state`: `ready`, `computing` when GitHub answered 202 while it computes the
statistic, or `empty` when GitHub answered a repository without commits with no content. Neither state is waited
for or retried, and neither carries data, so call the tool again later. GitHub's raw arrays and tuples are given
named members, and every list is bounded with the cut visible:

- `github.stats-contributors.get` answers `contributors`, most commits first, at most 100 with
  `contributors_truncated`. Each has `author` (an account, absent when GitHub reports none), `total` (commits
  over the whole history), and `weeks`, the most recent 52 oldest first, each with `week` (the Unix timestamp of
  the week start), `additions`, `deletions`, and `commits`, with `weeks_truncated`. For a repository of 10,000 or
  more commits GitHub reports additions and deletions as 0. `author` shows the members GitHub embeds, is never
  looked up further, and its `login` and `name` are untrusted data.
- `github.stats-commit-activity.get` answers `weeks`, at most 52 with `weeks_truncated`, each with `week`,
  `total`, and `days`, the commits of the seven days, Sunday first.
- `github.stats-code-frequency.get` answers `weeks`, the most recent 260 oldest first with `weeks_truncated`, each
  with `week`, `additions`, and `deletions` (a negative number, as GitHub sends it). GitHub refuses a repository
  of 10,000 or more commits with 422, which the tool reports as a failed request.
- `github.stats-participation.get` answers `all` and `owner`, the commits per week, oldest first, each at most 52
  with `all_truncated` and `owner_truncated`.
- `github.stats-punch-card.get` answers `entries`, at most 168 with `entries_truncated`, each with `day` (0 for
  Sunday through 6 for Saturday), `hour` (0 through 23), and `commits`.

`github.activity.list` lists one batch of the feed, newest first unless `direction` is `asc`. The filters are
`ref` (a branch name or a full ref such as `refs/heads/main`), `actor` (a login), `time_period` (`day`, `week`,
`month`, `quarter`, or `year`), `activity_type` (`push`, `force_push`, `branch_creation`, `branch_deletion`,
`pr_merge`, or `merge_queue_merge`), and `direction` (`asc` or `desc`); an unknown value is refused before GitHub
is contacted. Each activity has `id`, `node_id`, `before` and `after` (the commit SHAs of the ref around the
change), `ref` (untrusted data), `timestamp`, `activity_type`, and `actor` (an account, absent when GitHub
reports none, shown as GitHub embeds it and never looked up further). GitHub pages the feed by cursor: `limit`
sets the batch, `has_more` and `next_cursor` continue it, and a cursor of other filters or another repository is
refused; a following page GitHub announces with a cursor Qatlas cannot carry answers `invalid-response` rather
than a feed that looks complete. GitHub does not document which fine-grained permission the feed route checks.

## Repository lifecycle and collaborators

| Tool | Does |
| --- | --- |
| `github.repositories.create` | creates one repository under the token's own account or an organization |
| `github.repositories.fork` | forks a repository into the token's own account or an organization |
| `github.repositories.rename` | renames one repository under its owner; offered only where a connection's `tools` list names it |
| `github.repositories.delete` | deletes one repository permanently; offered only where a connection's `tools` list names it |
| `github.collaborators.list` | lists the collaborators of a repository |
| `github.collaborators.add` | invites an existing GitHub account as a collaborator, only a login the connection's targets name as `users/LOGIN`; offered only where a connection's `tools` list names it |
| `github.collaborators.update` | changes the permission of an existing collaborator; offered only where a connection's `tools` list names it |
| `github.collaborators.remove` | removes an existing collaborator; offered only where a connection's `tools` list names it |

`github.repositories.create` makes one new repository under the token's own account, or, with `owner`, under
an organization a connection names as an owner target; it is private by default. `owner` is an organization as
`orgs/LOGIN`; a user login is refused, since GitHub creates a repository only under the token's own account or
an organization. Left out, `owner` defaults to the connection's one organization owner target, when it names
exactly one; otherwise the repository is created under the token's own account. The answer's `owner` names the
account it actually landed under. A name already taken under the destination account answers
`invalid-request` with a clear message instead of a second attempt, since GitHub refuses it with HTTP 422.

The same request can set `homepage`, `has_issues`, `has_projects`, `has_wiki`, `has_downloads`, `is_template`,
`gitignore_template`, `license_template`, `allow_squash_merge`, `allow_merge_commit`, `allow_rebase_merge`,
`allow_auto_merge`, `delete_branch_on_merge`, `squash_merge_commit_title` and `_message`, `merge_commit_title`
and `_message`, and `hash_algorithm` (`sha1` or `sha256`, permanent; SHA-256 repositories are a preview of
GitHub). A setting left out keeps GitHub's default. Three more depend on the owner:

| Argument | Only under | Does |
| --- | --- | --- |
| `has_discussions` | the token's own account | enables discussions |
| `team` | an organization | grants the team with this slug access |
| `properties` | an organization | sets custom property values, in the form of [`github.custom-properties.set`](#custom-properties) |

`team` is read once before the create (`GET /orgs/{org}/teams/{slug}`), so only a team of that organization
gets access; an unknown one is refused and nothing is created. Targets and exclusions name no teams, so the
organization is their bound. `team` needs `github.team-repositories.set` and `properties` needs
`github.custom-properties.set` in the connection's `tools`, like those tools themselves: a team gains access, and
a property can decide which rulesets apply.

Refused with `invalid-request` before a secret is read: an argument of the other owner kind, a commit message
setting without its title, and all three merge methods switched off. GitHub may refuse other title and message
combinations, and settings the organization forbids. A `.gitignore` or license template creates an initial
commit even without `auto_init`. `delete_branch_on_merge: true` needs an organization owner there.
`not_applied` in the answer names requested settings GitHub reports with another value: the repository exists,
so set them afterwards. Settings the answer does not report (the templates, `team`, `hash_algorithm`) are not
compared.

`github.repositories.fork` forks a repository a connection allows into the token's own account or, with
`organization` (as `orgs/LOGIN`, the same restriction and target check as `owner` above), into an organization
the connection names as an owner target. `organization` has no default, unlike create, since a fork always
names a specific source repository and never falls back to a target it merely happens to allow. GitHub answers
asynchronously, so a large repository may still be importing once the call returns. Forking a repository
already forked into the same account does not create a second fork, so the tool is idempotent.

A connection with targets creates or forks under the token's own account only when a target names that account
as `users/LOGIN`, since the account behind the token may belong to a customer other than the one the targets
name. Targets without any user are refused with `invalid-request` before a secret is read. Otherwise a
connection with targets or exclusions reads the account once (`GET /user`) and refuses the call before the
change when no user target names it or an exclusion covers it. A fork still needs its source among the
repository targets, so such a connection names both, for example `repos/octo-org/*` and `users/octocat`.

`github.repositories.rename` gives one repository a new `name` (without the owner) under the same owner and is
offered only where a connection's `tools` list names it; no profile selects it. Both the current repository and
`owner/name` with the new name must lie inside the connection's targets and outside its exclusions, checked
before any credential is resolved; a refusal names neither. The new name follows the rules of a repository
name, a change of letter case alone is allowed, and the same name is refused. The tool sends one request, never
repeated; after a timeout, a server error, or an answer that does not name the requested owner and name, it
reports that the rename may have been applied, so read the repository before trying again. A name already taken
under the owner answers `invalid-request`. `repository` in the result is the new name, `previous` the old one.

GitHub forwards the old name on the web and for Git, but Qatlas never follows it: after a rename, the old name
no longer addresses the repository in any tool. Targets and exclusions that name the repository without `*`
stay as written and do not match the new name, so a user adjusts them. With such targets, add the new name
before the rename, as the tool refuses a new name outside the targets.

`github.repositories.delete` deletes one repository permanently and is offered only where a connection's
`tools` list names it. `confirm_name` must repeat the repository as `owner/name` exactly, checked before any
credential is resolved, since this cannot be undone.

`github.collaborators.list` reads the collaborators of a repository, paged, a cursor bound to the repository
and its filters.

`github.collaborators.update` changes the `permission` of one existing collaborator (`username`) of a repository
and `github.collaborators.remove` removes one; both are offered only where a connection's `tools` list names
them, and no profile selects them. The repository must lie inside the connection's targets and outside its
exclusions, and `username` must be a GitHub login, checked before any credential is resolved. `permission` is
`pull`, `triage`, `push`, `maintain`, `admin`, or the name of a custom repository role of the owning
organization; it is validated as a name without control characters or slashes, so custom roles work. Raising a
collaborator to `admin` is security-relevant: that user can change settings, invite others, and delete the
repository, so confirm it deliberately.

Both tools read the relationship first (`GET` answers 204 for a collaborator, 404 for none). For `update`, a
user who is no collaborator is refused with `invalid-request` and nothing is written, since the same `PUT`
would send an invitation; should GitHub nevertheless answer 201 (an invitation was created), the tool reports it
as a deviation and says to check the pending invitations, never as success. For `remove`, a user who is no
collaborator answers `not-found` without a `DELETE`. Each change is one request, never repeated; a timeout or
an unclear answer reports that the change may have been applied, so read the collaborators before trying again.
Messages carry no text from GitHub.

`github.collaborators.add` invites one existing GitHub account (`username`) to a repository with a `permission`
(the same values and custom role names as `update`). It is offered only where a connection's `tools` list names
it, and no profile selects it. It never takes an e-mail address, an invitation link, or a numeric ID: a
`username` containing `@` or consisting only of digits is refused. A confirmation shows no account details, so
the connection's targets decide who can be invited: the login must be named as an owner target `users/LOGIN`
(compared without case), otherwise the call is refused with `invalid-request` before a secret is read and
without a request. A connection without any `users/LOGIN` target cannot
invite anybody. Note that a target `users/LOGIN` also makes the repositories of that account reachable for the
tools that take a repository inside the targets.

After the checks the tool reads `GET /users/{login}`, which must be an account of type `User` with the same
login (the canonical spelling is used from then on), then the collaborator relationship: an account that is a
collaborator already is refused with `invalid-request` pointing to `github.collaborators.update`, and nothing
is written. A pending invitation of the same account is not a collaborator yet: the call sends it again, and
GitHub updates its permission. The single `PUT` answers `result: invited` (GitHub sent an invitation, which the invitee must
accept) or `result: added` (GitHub added the account directly, for example a member of the owning
organization), together with the login, the repository, and the permission. The result never carries an
invitation ID or link, even where GitHub returns them. Inviting with `admin` is security-relevant: that user can
change settings, invite others, and delete the repository, so confirm it deliberately. The change is one
request, never repeated; a timeout or an unclear answer reports that the change may have been applied, so read
the collaborators and the repository invitations before trying again. Messages carry no text from GitHub.

The token rights are listed under [Repositories, rulesets, and properties](setup.md#repositories-rulesets-and-properties).

The terminal editor's setup profile `repository-admin-reader` (not recommended) selects
`github.collaborators.list`, `github.rulesets.list`, `github.rulesets.get`, `github.custom-properties.get`, and the
four webhook reads below; it is not the recommended profile, which stays `read`, unchanged.

## Deploy keys and repository invitations

| Tool | Does |
| --- | --- |
| `github.deploy-keys.list` | lists the deploy keys of a repository, paged |
| `github.deploy-keys.get` | reads one deploy key by its `id` |
| `github.deploy-keys.delete` | revokes one deploy key; offered only where a connection's `tools` list names it |
| `github.repository-invitations.list` | lists the open invitations to a repository, paged |
| `github.repository-invitations.cancel` | withdraws one open invitation; offered only where a connection's `tools` list names it |

Every tool takes `repository` like the other repository tools, checked against the connection's targets and
exclusions before any credential is resolved. Creating a deploy key and creating or accepting an invitation are
not offered. The two read tools are not listed-only; they belong to no profile.

A deploy key's text (`key`) is an access value and no tool shows it. A reader gets `id`, `title`, `read_only`,
`verified`, `created_at`, `added_by`, `last_used`, `enabled`, `links` (the REST `url`, never fetched), and a
`fingerprint`, the `SHA256:` form GitHub and `ssh-keygen` show. GitHub's API sends no fingerprint, so Qatlas
computes it locally from the public key; it is absent when the key text cannot be read. `read_only` tells
whether the key can also push; an answer without `id`, `title`, or `read_only` is refused instead of guessed.

An invitation shows `id`, `node_id`, `repository`, `invitee`, `inviter`, `permissions`, `created_at`, and
`expired`. `invitee` and `inviter` carry the account members of `github.collaborators.list`, so a person's name
and email address appear as GitHub reports them, untrusted data. `repository` follows the repository view of
the other tools and keeps only its identifiers when the repository lies outside the connection's targets.
GitHub's `url` and `html_url` of an invitation are left out on purpose: they are the addresses through which the
invitee accepts the invitation.

Both change tools read first, then send one request that is never repeated. `deploy-keys.delete` reads the key
below the repository and sends the delete only when the answer names the requested id and this repository.
GitHub offers no read of one invitation, so `repository-invitations.cancel` looks for the id in the repository's
own invitation list, at most the newest 1000 entries, and sends the delete only when it finds the invitation
there; an id of another repository or beyond that window answers `not-found` or `invalid-response` and
nothing is sent. After a timeout or a server error, a change reports that it may have been applied; read the
list before trying again.

The token rights are listed under [Repositories, rulesets, and properties](setup.md#repositories-rulesets-and-properties).

## Visibility and transfer

| Tool | Does |
| --- | --- |
| `github.repositories.set-visibility` | narrows the visibility of one repository to `private` or `internal` |
| `github.repositories.transfer` | transfers one repository to an owner the connection names |

Both are listed-only, in no profile, and need the confirmation of a change. Each acts on one repository inside the
connection's targets, checked before a credential is resolved. Each sends exactly one request that is never
retried; after a timeout, a server error, or an unreadable answer the tool says the change may have been
applied, and no GitHub text reaches a message. `403` names the needed rights, `404` is `not-found`, and `422` is
an invalid request.

`set-visibility` takes `visibility` as `private` or `internal`. The input schema offers no other value, and
`public` is refused as an invalid request before any request, so a repository is never made public here. Only
`visibility` is sent. `internal` needs an organization on GitHub Enterprise. The answer gives `visibility` and
`private` as GitHub reports them; an answer for another repository or without a visibility is an
`invalid-response` that says the state is unclear.

`transfer` takes `confirm_name`, which repeats the repository as `owner/name` exactly, as for
`github.repositories.delete`, and `new_owner` as `users/LOGIN` or `orgs/LOGIN`. The connection must itself name
that owner as an owner target: a repository or project target of the owner does not imply it, a pattern does
not match it, an excluded owner is refused, and the current owner is refused. The new owner and `confirm_name`
are checked before a secret is read or GitHub is contacted, and a refusal quotes neither. `new_name` is optional
and must be a usable name; the destination `new_owner/new_name` must not be excluded. `team_ids` adds up to 50
teams and only with an organization as `new_owner`. The answer says only that GitHub accepted the request
(`accepted`); the transfer continues asynchronously, and to a user account it takes effect once that user accepts
it. Qatlas does not follow the repository to its new owner; the connection covers it afterwards only if its
targets name the new place.

The token rights are listed under [Repositories, rulesets, and properties](setup.md#repositories-rulesets-and-properties).

## GitHub Pages

| Tool | Does |
| --- | --- |
| `github.pages.get` | reads the Pages site of a repository |
| `github.pages-builds.list` | lists the Pages builds of a repository, paged |
| `github.pages-builds.get` | reads one build by its numeric `build_id`, or the most recent one with `build_id: "latest"` |
| `github.pages-health.get` | reads the DNS health check of the custom domain of the site |
| `github.pages.delete` | turns the Pages site of a repository off |

The four reads only read and take `repository` like the other repository tools, checked against the
connection's targets and exclusions before any credential is resolved. They belong to no profile and are not
listed-only. `github.pages.delete` is listed-only, in no profile, and needs the confirmation of a change: it
sends one `DELETE` that is never retried, and after a timeout, a server error, or an unreadable answer it says the
change may have been applied. GitHub answering `404` (no site, or none the token may see) is `not-found`, `422`
is an invalid request, and `409` is reported as a refusal in the current state, none with GitHub's text. The
published site goes offline; the repository stays. Creating or changing a Pages site, which would publish content
to anyone, and triggering a build are not offered.

The site shows `status`, `cname`, `protected_domain_state`, `pending_domain_unverified_at`, `custom_404`,
`build_type`, `source` (`branch`, `path`), `public`, `https_certificate` (`state`, `description`, `domains`,
`expires_at`; at most 100 domains, `domains_truncated` says so), `https_enforced`, and `links` (the REST `url` and
the site's `html_url`). A build shows `status`, `error` (`message`), `pusher` (the account members of
`github.collaborators.list`), `commit`, `duration` in milliseconds, `created_at`, `updated_at`, and `links`.
GitHub names no build id in its build object, so none is shown; it is the last part of the build `url`. A member
GitHub leaves out or sets to `null` is absent, never replaced by a default. An answer that does not prove it
belongs to the requested repository, or a build of another id, is refused as `invalid-response`.

The first request of `github.pages-health.get` makes GitHub start the check in the background and answers
`ready: false` without a result; a later request answers `ready: true` with `domain` and, where GitHub reports
one, `alt_domain`, each with every finding GitHub documents. A site without a custom domain answers `400` or
`422` from GitHub; the tool says so without GitHub's text.

The custom domain, source branch and path, certificate domains, DNS findings, build errors, and every address
come from the repository owner or from DNS and are untrusted data. No address is ever fetched. The reads are
sent once; a timeout is reported and not repeated.

The token rights are listed under [Repositories, rulesets, and properties](setup.md#repositories-rulesets-and-properties).

## Autolinks: reference links of a repository

| Tool | Does |
| --- | --- |
| `github.autolinks.list` | lists the autolinks of a repository; GitHub does not page this list |
| `github.autolinks.get` | reads one autolink by its `id` |
| `github.autolinks.create` | creates one autolink from `key_prefix` and `url_template`, optionally `is_alphanumeric` (GitHub's default is true); not idempotent |
| `github.autolinks.delete` | deletes one autolink; offered only where a connection's `tools` list names it |

An autolink turns text such as `TICKET-123` into a link for every reader of the repository, so it can lead
readers to an address outside the repository. `key_prefix` and `url_template` are untrusted data and are
never fetched. `github.autolinks.create` checks `url_template` before a credential is resolved: it must be an
`https` address without user information, contain the placeholder `<num>` exactly once, and be at most 2048
characters. Reachability of the address is not checked.

`github.autolinks.delete` first reads the `id` under the repository, so an `id` the repository does not hold
answers `not-found` without a `DELETE`, then sends exactly one `DELETE`. Every change needs its own
confirmation, is sent once without a retry, and reports an unclear outcome as uncertain. Reads return every
documented member: `id`, `key_prefix`, `url_template`, `is_alphanumeric`, and `updated_at` where GitHub sends it.
The token rights are listed under [Repositories, rulesets, and properties](setup.md#repositories-rulesets-and-properties).

## Rulesets: repository and organization governance

| Tool | Does |
| --- | --- |
| `github.rulesets.list` | lists the rulesets of a repository or an organization |
| `github.rulesets.get` | reads one ruleset |
| `github.rulesets.create` | creates one new ruleset; offered only where a connection's `tools` list names it |
| `github.rulesets.update` | replaces one ruleset as a whole; offered only where a connection's `tools` list names it |
| `github.rulesets.delete` | deletes one ruleset permanently; offered only where a connection's `tools` list names it |

The reads cover the rulesets of a repository or, with `organization` instead of `repository`, of an
organization a connection allows. The three changes are listed only, since a ruleset governs what a repository
or an organization allows at all.

Every call takes exactly one of `repository` (as `OWNER/REPO`, checked against the connection's repository
targets like every other repository tool) or `organization` (as `orgs/LOGIN`, checked against its owner
targets like [`github.teams.list`](accounts.md#organization-teams)); giving both or neither is an invalid
request, checked before a credential is resolved, so a call never falls back to a target it did not name. A
ruleset identifier from one target is unknown under another: `github.rulesets.get`, `.update`, and `.delete`
answer `not-found` for an `id` GitHub does not hold under the given repository or organization, whichever
GitHub does not distinguish from one it merely does not show to this token.

`includes_parents` applies to a repository only: the list ignores it for an organization, which has none to
inherit from, while the single read refuses it there, since dropping it silently would hide a mistaken call.
A list cursor is bound to the target and to every filter, so a cursor of other filters is refused.

In a list entry, `source` stays the repository or organization the list was read from and `source_name` is
where GitHub configures the ruleset, which differs for a ruleset inherited from an organization. GitHub's list
may omit the conditions, rules, and bypass actors; the list reports them where GitHub sends them and leaves
one out, marked, when it exceeds a bound, because a cut rule would state another rule.

`github.rulesets.create` and `github.rulesets.update` take a ruleset definition. `target` `repository`
selects repositories instead of refs for an organization ruleset. Every field is GitHub's own shape, passed
through as given and read back the same way, untrusted data; only the top-level required fields, the enums,
and the array and byte-size bounds are checked before a credential is resolved. `github.rulesets.update`
sends the whole definition in one `PUT` that replaces the ruleset as a whole and is idempotent as long as
nothing else changes the ruleset between two identical calls; `github.rulesets.create` is not, since a
repeated call creates a second ruleset.

## Webhooks: reading, pausing, and deleting existing ones

| Tool | Does |
| --- | --- |
| `github.webhooks.list` | lists the webhooks of a repository or an organization |
| `github.webhooks.get` | reads one webhook |
| `github.webhooks.pause` | pauses one webhook (sends only `active: false`) |
| `github.webhooks.resume` | resumes one paused webhook (sends only `active: true`) |
| `github.webhooks.delete` | deletes one webhook permanently, with its delivery log |
| `github.webhook-deliveries.list` | lists the recent deliveries of one webhook, without headers and payloads |
| `github.webhook-deliveries.get` | reads one delivery with its masked address and its cut headers and payloads |

The four reads are offered like every read; the three changes are offered only where a connection's `tools`
list names them. The tools never create a webhook, change its address,
configuration, or secret, send a ping or a test, or redeliver a delivery: each of those sends a request to an
address. Pausing and resuming therefore send nothing but `active`.

Every call takes exactly one of `repository` or `organization`, checked and refused like
[the ruleset tools](#rulesets-repository-and-organization-governance), before a credential is resolved,
and the target must not be excluded. A `hook_id` or `delivery_id` from one target is unknown under another and
answers `not-found`. Pause, resume, and delete first read the webhook below the chosen target and refuse an
answer that names another webhook; the delivery tools read the webhook first as well, and the delivery log
refuses a delivery GitHub answers with another identifier. Each change is one request, confirmed, never
repeated; an unclear outcome says the change may have been applied.

The target address, headers, and payloads are untrusted data and often hold credentials, so they are shown
masked and cut, and never fetched:

- `config.url` and the delivery's `url` keep scheme, host, and port. Userinfo and the fragment are dropped;
  every path segment other than a common route word (`hooks`, `webhook`, `services`, `github-webhook`, and a few
  more), every query value, and every query key without a value become `***`, and the address is cut at 200
  characters. `url_masked` is true when anything was replaced or the address was not a readable http or https
  address, and `url_truncated` when it was cut.
- `config.secret` is never read into the output. Other configuration members of non-`web` hooks are left out.
- A delivery's `request` and `response` show at most 50 headers with values cut at 200 characters. Any header
  whose name contains `authorization`, `cookie`, `token`, `secret`, `signature`, `api-key`, `apikey`,
  `password`, `credential`, or `session` (so also `X-Hub-Signature-256`) is left out and counted in
  `headers_omitted`. The payload is compact JSON text (for the response, the text GitHub reports) cut at 2000
  characters; `payload_truncated` says so.

The output carries every member of GitHub's webhook and delivery objects (REST OpenAPI 1.1.4, rest-api-description
commit 99b1432 of 2026-11-04) except these, left out for the reasons given: `config.secret` and any configuration
member besides `url`, `content_type`, and `insecure_ssl` (credentials, or free-form), and the headers named
above (credentials). The `url`, `test_url`, `ping_url`, and `deliveries_url` of a webhook are GitHub's REST
addresses and appear under `links`; they are never fetched. `config.insecure_ssl` is reported as text, since
GitHub sends a string or a number. The delivery list does not take GitHub's `redelivery` filter. The webhook
list is paged by page number, the delivery log by GitHub's own cursor, both through Qatlas' bound `cursor`.

## Branch protection and branch rules

| Tool | Does |
| --- | --- |
| `github.branch-protection.get` | reads the protection of one branch |
| `github.branch-protection.set` | replaces the whole protection of one branch; offered only where a connection's `tools` list names it |
| `github.branch-protection.delete` | removes the whole protection of one branch; offered only where a connection's `tools` list names it |
| `github.branch-rules.get` | lists the rules that effectively apply to one branch, from every ruleset that covers it |

All four act on one repository inside the connection's targets, checked before a secret is read, and take
`branch` as a plain name: an empty name or one with a `refs/heads/` prefix is an invalid request. Qatlas escapes
the name as one path segment and sends only the fixed routes `branches/{branch}/protection` and
`rules/branches/{branch}`. A missing branch answers `not-found`.

`github.branch-protection.get` answers `state` `protected` with `protection`, or `state` `unprotected` without
it where GitHub reports "Branch not protected"; that is a state, not an error. `protection` holds every
field of GitHub's protected branch: `required_status_checks`, `enforce_admins`,
`required_pull_request_reviews` with its dismissal restrictions and bypass allowances, `required_signatures`,
`restrictions`, the switches `required_linear_history`, `allow_force_pushes`, `allow_deletions`,
`block_creations`, `required_conversation_resolution`, `lock_branch`, and `allow_fork_syncing`, and the REST
addresses GitHub names as `links`, untrusted data and never fetched. Users, teams, and apps appear as account
objects, at most 100 of each; a longer list is cut and marked `*_truncated`. The deprecated `contexts` of the
status checks is reported next to `checks`.

`github.branch-protection.set` sends the whole protection in one `PUT`, which GitHub applies as a whole: a
setting that is not sent is reset. The tool therefore requires every setting and never fills in a default:
`required_status_checks`, `enforce_admins`, `required_pull_request_reviews`, `restrictions`,
`required_linear_history`, `allow_force_pushes`, `allow_deletions`, `block_creations`,
`required_conversation_resolution`, `lock_branch`, and `allow_fork_syncing`. A setting left out is an invalid
request, checked before a credential is resolved and without any request. `required_status_checks`,
`required_pull_request_reviews`, and `restrictions` take an object or an explicit `null` (no such rule);
`enforce_admins` and `allow_force_pushes` take a bool or `null`, which GitHub reads as `false`; the other
settings take a bool.

The objects follow GitHub's field names. `required_status_checks` needs `strict` and `checks`, a list of
`context` with an optional `app_id` (`-1` accepts any app); the deprecated `contexts` is not accepted.
`required_pull_request_reviews` needs `dismiss_stale_reviews`, `require_code_owner_reviews`,
`required_approving_review_count` (0 to 6), and `require_last_push_approval`; `dismissal_restrictions` and
`bypass_pull_request_allowances` are optional and take `users`, `teams`, and `apps`. `restrictions` needs
`users` and `teams` and takes optional `apps`. Users, teams, and apps are logins and slugs of existing accounts,
at most 100 each: they are texts that name who may push, dismiss, or bypass, and nothing is created for them.
GitHub accepts user and team restrictions and dismissal restrictions for organization repositories only.

The answer is the protection GitHub reports after the change. The change is sent once; after a timeout, a
server error, or an unreadable answer the refusal says the change may have been applied, and nothing is
repeated. Sending the same settings again leaves GitHub in the same state.

`github.branch-protection.delete` removes the protection in one request that is never repeated, with the same
uncertainty message; the removed settings are not kept. A branch without protection answers `not-found`.
Both changes are listed only, since they change what a branch allows at all.

`github.branch-rules.get` reads the rules that apply to the branch from the repository's rulesets and the
rulesets inherited from its organization. Each rule reports `type`, its `parameters` in GitHub's own shape, the
`ruleset_source_type` (`Repository` or `Organization`), the `ruleset_source`, and the `ruleset_id`; parameters
beyond the bounds of a free-form member are left out and marked `parameters_omitted`, because a cut rule would
state another rule. The list is paged with `limit` and a cursor bound to the repository and the branch.

Only these four routes are reachable. The partial routes of the protection (`enforce_admins`,
`required_status_checks`, `required_pull_request_reviews`, `required_signatures`, and `restrictions/*`) are not
offered: `get` reads and `set` replaces each of them as part of the whole protection. The token rights are listed
under [Repositories, rulesets, and properties](setup.md#repositories-rulesets-and-properties).

## Custom properties

| Tool | Does |
| --- | --- |
| `github.custom-properties.get` | reads the property values of a repository or the property schema of an organization |
| `github.custom-properties.set` | sets or removes property values, or creates or replaces property definitions; offered only where a connection's `tools` list names it |

Every call takes exactly one of `repository` or `organization`, the same exclusive selection, checks, and
refusals as [Rulesets](#rulesets-repository-and-organization-governance).

`github.custom-properties.get` reads the custom property values of a repository or, with `organization`, the
custom property definitions (schema) an organization declares. It never reads the values GitHub holds for the
repositories of an organization: that GitHub route names repositories by a bare list of names the caller
supplies, and binding that list to the connection's own repository targets would need a second, independent
allow-list check this tool does not perform, so the narrower reading is a schema read only.

`github.custom-properties.set` is listed only, since a custom property can gate what a ruleset condition
matches. For a repository it takes `properties` and sets or removes property values, a `value` of `null`
removing one; for an organization it takes `definitions` and creates or replaces property definitions, the
smaller scope that already covers the official custom properties write for a single repository, since that is
offered through the repository target; only one of `properties` or `definitions` may be given, matching the
exclusive target. A name the organization already declares is replaced, so a repeated call is idempotent.
GitHub answers a repository set with no body, so the tool echoes back the values sent; an organization set
answers the definitions GitHub created or replaced. Every field is checked before a credential is resolved:
the exclusive target and argument, the array bounds a JSON schema's `maxItems` cannot enforce by itself, and
the size of the whole request.

## Repository settings

| Tool | Does |
| --- | --- |
| `github.repository-settings.get` | reads the description, homepage, topics, feature switches, default branch, visibility, archived state, and merge settings of one repository |
| `github.repository-settings.update` | changes the description, homepage, feature switches, template and forking flags, default branch, archived state, and merge settings of one repository |
| `github.repository-topics.set` | replaces the topic list of one repository |

All three belong to the Actions administrator group, so they are listed only, never part of a starting profile, and
chosen with the profile `actions-admin` or by name in a `tools` list. All act on one repository inside the
connection's targets; a repository outside them is refused before a secret is read or GitHub is contacted,
without naming it.

`get` answers exactly the fields of its output schema and nothing else of the repository. GitHub leaves the merge
fields out for a token without write access; they are absent then. Description, homepage, and topics are untrusted
text of the repository owner; the homepage address is never fetched.

`update` accepts only the arguments of its input schema. At least one value is required, and
only the values given are sent in one `PATCH` request that is never retried; after a timeout, a server error,
or an unreadable answer the refusal says the change may have been applied. The name changes only through
`github.repositories.rename`; visibility only narrows through `github.repositories.set-visibility` and
a transfer is a tool of its own, see [Visibility and transfer](#visibility-and-transfer). Security settings, deletion,
rulesets, and the Actions settings are not reachable. Archiving makes the repository read-only, and unarchiving (`archived: false`) needs
the same administrator role. GitHub refusing a value, such as a `default_branch` that is no existing branch, is an
invalid request that names no text from GitHub. Giving `allow_merge_commit`, `allow_squash_merge`, and
`allow_rebase_merge` all as `false` is refused locally, before any request; the current state is not read for that check. The answer names
the settings the call gave with the values GitHub reports, and carries no `before` value, since the change is
the only request. A refusal for a missing right names the permission below, never text from GitHub.

`github.repository-topics.set` replaces the whole topic list in one `PUT` request that is never retried, with the same
uncertainty message as `update`. A list holds at most 20 distinct topics of lowercase letters, digits, and hyphens,
each starting with a letter or digit and at most 50 characters; an empty list removes all topics. Anything else is
refused before a secret is read. The answer lists the topics GitHub reports, untrusted text; a list that differs from
the one sent is an error that says the state is unclear.

The token rights are listed under [GitHub Actions](setup.md#github-actions), whose rule for a token of its own they follow.

## Repository traffic

| Tool | Does |
| --- | --- |
| `github.traffic-views.get` | reads the page views of a repository over the last 14 days |
| `github.traffic-clones.get` | reads the clones of a repository over the last 14 days |
| `github.traffic-paths.list` | lists the ten most visited paths of the last 14 days |
| `github.traffic-referrers.list` | lists the ten referrers with the most visits of the last 14 days |

All four read one fixed GitHub route for the repository the call names, and change nothing. The views and the
clones answer the totals `count` and `uniques` and one entry per span with `timestamp`, `count`, and `uniques`;
`per` is `day` (the default) or `week`, and any other value is refused before a request is sent. The paths
carry `path`, `title`, `count`, and `uniques`, the referrers `referrer`, `count`, and `uniques`. GitHub keeps
traffic for 14 days only and lists no more than the top 10 paths and referrers, so no older figure and no
longer list exists. The tools report aggregate numbers only, never an individual visitor.

Paths, titles, and referrers come from visitors: they are untrusted data, are cut (a path at 4096 characters,
a title and a referrer at 200), and are never fetched. GitHub shows traffic only to a token with push access to
the repository, so a refusal says that. The token rights are listed under
[Repositories, rulesets, and properties](setup.md#repositories-rulesets-and-properties). No setup profile ticks
these tools; list them in a connection's `tools`.

## Repository subscriptions

| Tool | Does |
| --- | --- |
| `github.repository-subscriptions.set` | watches, ignores, or unsubscribes a repository |

The tool belongs to the [notifications](notifications.md#notifications) of the account behind the token and
follows their rules for confirmation, idempotency, and the setup profile `notifications`. It takes
`repository` like the other repository tools. The repository subscription is GitHub's watching endpoint; see
[Repositories, rulesets, and properties](setup.md#repositories-rulesets-and-properties) for its token.

## Stars

| Tool | Does |
| --- | --- |
| `github.stars.list` | lists the repositories the account has starred, in batches, with the time each was starred and the repository in full |
| `github.stars.add` | stars one repository; a repository already starred is left as it is |
| `github.stars.remove` | unstars one repository; a repository that is not starred is left as it is |

`github.stars.list` reads data of the account behind the token as a whole and follows the
[account-wide rule](accounts.md#account-wide-tools); on a connection without repository or project targets, it
narrows its answer to the starred repositories of the owners the targets name, when it names any. It asks
GitHub for the star media type, which is what carries the star time; `sort` and `direction` reach GitHub only
when set, so the order stays GitHub's own by star time otherwise, and bind the cursor only while set. The
repository follows the [result object rules](README.md#result-objects).
`github.stars.add` and `github.stars.remove` take `repository` like every other repository tool and check it
against the targets before a secret is read.

Starring and unstarring are naturally idempotent: GitHub answers both with no content whatever the
repository's previous state. Before sending either, Qatlas reads whether the repository is already starred;
a repository already in the requested state is reported with `changed: false` and nothing further is sent.
Otherwise the change travels once, as every change here does, and the answer names the state afterward.

The token rights are listed under [Stars](setup.md#stars).

The terminal editor's setup profile `stars` selects `github.stars.list`, `github.stars.add`, and
`github.stars.remove`; every star or unstar needs its own confirmation. It is not the recommended profile,
which stays `read`, unchanged. The profile `discovery` is described under [accounts](accounts.md#account-wide-tools).

## Search

| Tool | Searches |
| --- | --- |
| `github.repositories.search` | repositories, optionally sorted by `sort` and `order`, with `text_matches` on request |

It reads GitHub's own search index with `terms`, under the rules described in [Search](search.md), and
forces the [target qualifiers](search.md#target-scoping). `sort` and `order` are arguments of their own, never
part of `terms`, and GitHub's best match order stays when they are omitted. A match carries the repository
under the [result object rules](README.md#result-objects), beside its compact members. The code and commit
search are described with the [code](code.md#search), the user and organization search with the
[accounts](accounts.md#search).

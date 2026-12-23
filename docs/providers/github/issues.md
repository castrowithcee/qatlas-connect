---
description: >
  Describes the GitHub issue tools: issue and comment reads and changes, labels, milestones, sub-issues, issue dependencies, issue events and timelines, assignees, issue types, issue fields, reactions, assigning Copilot to an issue, and issue search.
type: knowledge
edit: shared
created: 2026-10-22
updated: 2026-12-23
---

# GitHub issues

The issue tools of the [GitHub provider](README.md). Every tool takes `repository` as described under
[the target of a call](README.md#the-target-of-a-call); a change needs the confirmation described under
[confirmed changes](README.md#confirmed-changes).

## Reading issues and comments

`github.issues.list` and `github.issues.get` read issues only. `github.comments.list` reads the comments of
one issue, oldest first, and is the only issue tool that returns comments. It and
`github.pull-request-comments.list` answer GitHub's issue comment in full. The object a call names is fixed by
the call and not repeated in every entry: a comment carries no issue, pull request, or repository, and a
sub-issue not the address of its parent. Rendered variants repeat the text field in another format and add no
content. A comment reports its reactions and edit history as counts, and reaction groups only for kinds
somebody gave.

Every issue tool reads GitHub's issue in full without rendered body variants, the pull request member (pull
requests are refused), and the repository object where the call fixes it. `github.issues.get` answers by default
the flat members with the full body, without the account, detail, and address members; `github.issues.create`,
`github.issues.update`, `github.issues.close`, and `github.issues.reopen` answer only `id`, `number`, `state`,
`state_reason`, `url`, and `repository` (`github.issues.create` adds `applied` and `not_applied` when the call
asked for type, milestone, issue fields, or a parent), and `github.comments.create` and `github.comments.update` only `id`,
`database_id`, `url`, and `repository`. `full` answers the whole issue or comment, and `fields` picks members. `github.issues.list` reads a page in
several smaller queries, since one query for a page of 100 issues exceeds GitHub's resource limits; a
failed query fails the whole call. Its lists take at most 10 entries per issue (20 labels), and it cuts the
body. It reads projects only with `project_details`; the token rights are listed under [Issues and comments](setup.md#issues-and-comments). `projectV2(number:)` and `hovercard` are queries, not answer fields.

## Changes

| Tool | Does |
| --- | --- |
| `github.issues.create` | opens one issue, optionally with type, milestone, issue fields, and parent issue |
| `github.issues.update` | replaces the given fields; left-out fields stay |
| `github.issues.close` | closes an issue with a `state_reason` |
| `github.issues.reopen` | opens a closed issue again |
| `github.issues.lock` | locks the conversation of an issue or pull request, optionally with a `lock_reason`; offered only where a connection's `tools` list names it |
| `github.issues.unlock` | unlocks the conversation of an issue or pull request |
| `github.issues.pin` | pins an issue to the top of the repository's issue list |
| `github.issues.unpin` | releases the pin of an issue |
| `github.comments.create` | writes exactly one comment on one issue |
| `github.comments.update` | replaces the body of one comment |
| `github.comments.delete` | deletes one comment permanently; offered only where a connection's `tools` list names it |
| `github.comments.hide` | hides one issue comment, pull request conversation comment, review, or pull request line comment with a reason |
| `github.comments.unhide` | shows a hidden issue comment, pull request conversation comment, review, or pull request line comment again |

`github.issues.create` takes four optional arguments that set more of the new issue in the same request:
`type` and `milestone` as `github.issues.update` takes them, `issue_fields` as the entries of the `fields`
argument of `github.issue-fields.set` (`delete` does not apply to a new issue), and `parent_number` with an
optional `parent_repository` as `github.sub-issues.add` names a sub-issue's repository. GitHub's "Create an
issue" route takes `type`, `milestone`, `issue_field_values`, and `parent_issue_id`
(<https://docs.github.com/en/rest/issues/issues>). The route names a field by its numeric id and a select value
by option name, and the parent by its numeric issue id, so Qatlas reads the issue fields of the repository and
the parent issue before it creates anything and translates the node identifiers of `issue_fields`. An unknown
field or option, a value of the wrong kind, an unreadable parent, a repository or parent outside the connection's
targets, or one it excludes refuses the call before the create request, and a malformed value before any
request. Every requested value is then proven from GitHub's answer, or from one read of the new issue when the
answer lacks it, and compared by value for issue fields. GitHub drops a type, a milestone, or field values
silently, for example without push access or with issue fields not enabled for the owner. The answer lists the
proven values in `applied` and every other one in `not_applied` with `result` `not_set` or `not_verifiable`
(the read failed) and the `tool` that sets it on the existing issue: `github.issues.update`,
`github.issue-fields.set`, or `github.sub-issues.add`. The issue exists in both cases and the call is not an
error; it is never repeated, since a repeat opens a second issue.

The `status` argument of the same route is not offered by this tool or `github.project-issues.create`: GitHub has
issue statuses in public preview, subject to change.

```json
{"number":101,"state":"open","url":"https://github.com/octo-org/example/issues/101","repository":"octo-org/example",
 "applied":{"type":"Bug","milestone":3,"issue_fields":["IF_kwDOAxxxx"]},
 "not_applied":[{"argument":"parent","result":"not_set","tool":"github.sub-issues.add"}]}
```

Issues and comments are written through REST. `labels` and `assignees` replace the whole set; `[]` removes
every entry. GitHub creates a label the repository does not have yet, so a misspelled name adds a new label;
Qatlas does not check label names beforehand. Before an existing issue changes or gets a comment, Qatlas
reads it once and refuses a pull request of the same number. Bodies and comments are stored exactly as given
and never interpreted. `github.issues.get`, `github.issues.update`, `github.issues.close`,
`github.issues.reopen`, `github.comments.list`, and `github.comments.create` refuse the number of a pull
request as `invalid-request` and name the number and the repository, with a classic and a fine-grained token
alike; a change is never sent. A fine-grained token without access to pull requests is refused by GitHub on
such a number; only then Qatlas looks the number up once, and a refusal that names no pull request stays
`permission`. A pull request's own conversation comments are read and written by
`github.pull-request-comments.list` and `.create`
([Pull request reviews and comments](pull-request-reviews.md#pull-request-reviews-and-comments)); an issue number
given to either is refused as `invalid-request`.

```text
qconnect: invalid-request: number 39 in repository octo-org/example is a pull request; issue tools do not handle pull requests
```

`github.issues.update` sets the milestone of an issue by the number `github.milestones.list` reports. `0` removes
the issue's current milestone, since a milestone number is never `0` and GitHub itself is asked with an explicit
`null` in that case. A milestone-only change is enough on its own.

`github.comments.update` and `github.comments.delete` address one existing issue comment by its `comment_id`,
the numeric identifier GitHub reports in a comment's URL after `#issuecomment-`. The `id` of
`github.comments.list` and `github.comments.create` is a GraphQL identifier the issue comment REST route does
not accept, so every comment tool also reports the numeric one as `database_id`; the reaction tools under
[Reactions](#reactions) take it for kind `issue_comment`. `github.pull-request-review-comments.list` and
`.reply` report the numeric identifier a line comment needs as `id`, since GitHub gives that route no GraphQL
identifier. Both change tools read the comment first: its route scopes it to the connection's bound
repository, so a comment of another repository answers `not-found`, and a pull request's own conversation
comment is refused as `invalid-request` before anything changes. `github.comments.delete` removes a comment
permanently and is offered only where a connection's `tools` list names it, as `github.labels.delete` is.

`github.issues.lock`, `github.issues.unlock`, `github.issues.pin`, and `github.issues.unpin` take only the `number`
of an issue, and for lock and unlock of a pull request too; `github.issues.lock` also takes an optional `lock_reason`: `off-topic`, `too heated`, `resolved`, or
`spam`, checked before anything is sent. Each tool first reads the issue below the connection's repository, so a
number GitHub does not hold there is `not-found`; `github.issues.pin` and `github.issues.unpin` refuse a pull
request number as `invalid-request`, since GitHub pins only issues, while `github.issues.lock` and
`github.issues.unlock` accept one, as GitHub locks a pull request's conversation on the same route, and mark the
answer `is_pull_request`; only then it sends exactly one request that is never repeated. Locking and unlocking are one REST request each. GitHub
offers pinning only as a GraphQL mutation on a node identifier, which the caller never supplies: it is the
`node_id` of that read. `github.issues.lock` is offered only where a connection's `tools` list names it, because
it shuts everyone without push access out of the conversation. Locking a locked issue and unlocking an unlocked one
succeed, as GitHub answers both; pinning or unpinning follows what GitHub's mutation answers. A repository holds at
most three pinned issues: GitHub's refusal of a fourth is reported as its own message that names the limit, not
GitHub's text. The answers hold the `number` and the state (`locked` with the `lock_reason` that was sent, or
`pinned`) and never issue text. An outcome that stays unclear after a timeout or a dropped connection is reported
as uncertain, not as failure or success.

`github.comments.hide` and `github.comments.unhide` minimize and restore one object, chosen by `kind`:
`issue-comment` (the `comment_id` above), `pull-request-comment` (the `comment_id` of a conversation comment of a
pull request, together with the `pull_number` of that pull request), `review` (the review `id` together with the
`pull_number` of its pull request), or `review-comment` (the `id`
`github.pull-request-review-comments.list` reports). `pull_number` is required for `review` and
`pull-request-comment` and refused for the other kinds. `github.comments.hide` also needs a `reason`: `SPAM`,
`ABUSE`, `OFF_TOPIC`, `OUTDATED`, `DUPLICATE`, or `RESOLVED`. GitHub offers the change only as a GraphQL mutation
on a node identifier, which the caller never supplies: the tool first reads the object by its REST route below
the connection's repository, checks that the object names that repository, and sends the `node_id` of that
answer in exactly one mutation that is never repeated. An object of another repository, or one GitHub does not
hold there, is `not-found` and nothing is sent. A pull request's own conversation comment is refused for `kind`
`issue-comment` as `invalid-request`, like `github.comments.update` refuses it, and the message names
`pull-request-comment`. For that kind the comment is read by the issue comment route and must belong to exactly
the given `pull_number` of the repository, else `not-found`; a number that names an issue is refused as
`invalid-request`, as the pull request comment tools refuse it.
Both tools are idempotent: hiding a hidden object or showing a visible one succeeds and reports the state GitHub
answers. The answer holds `kind`, `id`, `hidden`, and, while the object is hidden, the `reason` GitHub reports; it
never holds comment text. An outcome that stays unclear after a timeout or a dropped connection is reported as
uncertain, not as failure or success.

## Issue search

`github.issues.search` searches issues, never pull requests: it forces `is:issue` ahead of `terms`, next to the
target qualifiers described under [Search](search.md). Its filters are arguments of their own, never
part of `terms`. With `advanced_search` or `search_type` set, GitHub reads the query differently, so every match
is also checked against the connection's targets, and an answer outside them is refused as an invalid response.

## Labels

`github.labels.list` and `github.labels.get` read the labels of a repository; `github.labels.create` and
`github.labels.update` change them; `github.labels.delete` removes one permanently and is offered only where a
connection's `tools` list names it, since it also strips the label from every issue and pull request that
carries it. A label is addressed by its `name`, matched exactly and URL-encoded as one opaque path segment, so
a name with a space or another special character still reaches the right label. The names `.` and `..`, which
GitHub cannot address as a label, are refused as `name` and as `new_name` before any request.

| Tool | Does |
| --- | --- |
| `github.labels.list` | lists one bounded batch of the labels of a repository |
| `github.labels.get` | reads one label by name |
| `github.labels.create` | creates one new label; a name GitHub already holds is refused with a clear message |
| `github.labels.update` | changes a label's name, color, or description; at least one of them is required |
| `github.labels.delete` | deletes one label permanently; offered only where a connection's `tools` list names it |

`github.labels.list` is paged the same way [branches and tags](code.md#repository-contents-tree-blame-commits-branches-and-tags)
are, by GitHub's `Link` response header; see the [cursor contract](README.md#cursor-contract).

`github.labels.create` refuses a name the repository already holds as an `invalid-request` that names the
repeated name, checked by GitHub, rather than with the generic "rejected as invalid" message. Every argument
is checked before a credential is resolved, and a name or description carrying a control character is
refused.

GitHub keeps a label under a repository's issues and pull requests rather than under a scope of its own. The
token rights are listed under [Issues and comments](setup.md#issues-and-comments).

## Milestones

`github.milestones.list` and `github.milestones.get` read the milestones of a repository; `github.milestones.create`
and `github.milestones.update` change them; `github.milestones.delete` removes one permanently and is offered
only where a connection's `tools` list names it, as `github.labels.delete` is, since it also clears the milestone
of every issue and pull request that carries it. A milestone is addressed by its `number` in the chosen
repository only; milestones exist per repository, not per organization.

| Tool | Does |
| --- | --- |
| `github.milestones.list` | lists one bounded batch of the milestones of a repository, paged like [labels](#labels) by GitHub's `Link` response header |
| `github.milestones.get` | reads one milestone by number, with every member GitHub documents |
| `github.milestones.create` | creates one milestone from `title` and, optionally, `state`, `description`, and `due_on` |
| `github.milestones.update` | changes `title`, `state`, `description`, or `due_on` of one milestone; only the given values are sent and at least one is required |
| `github.milestones.delete` | deletes one milestone permanently; offered only where a connection's `tools` list names it |

Every argument is checked before a credential is resolved. `title` is 1 to 255 characters, `description` at most
65536 characters, and both are refused when they carry a control character. `state` is `open` or `closed`.
`due_on` is an ISO 8601 timestamp such as `2026-03-01T00:00:00Z` and is refused otherwise. `github.milestones.update`
clears a description with `""`; a due date cannot be cleared, since GitHub documents no way to do so. Titles and
descriptions are untrusted data and never appear in a message.

Each change is exactly one request that is never repeated. After a timeout, a dropped connection, a server error,
or an unreadable answer the outcome is reported as uncertain, not as failure or success. `github.issues.update`
sets or removes the milestone of an existing issue instead, under [Changes](#changes). The token rights are listed
under [Issues and comments](setup.md#issues-and-comments).

## Sub-issues

`github.sub-issues.list` reads one bounded batch of the sub-issues of one issue in their priority order;
`github.sub-issues.add` adds one and `github.sub-issues.reprioritize` moves one, both needing confirmation;
`github.sub-issues.remove` detaches one and needs confirmation as well, but is not listed-only, because it only
removes the relationship between the two named issues and deletes neither. A sub-issue is named by its issue
`number`, in the bound repository unless `sub_issue_repository` (as `OWNER/REPO`) names another one; that other
repository must lie inside the connection's targets as well, checked before any credential is resolved, since
GitHub allows a sub-issue relationship to cross repositories and organizations.

`github.sub-issues.list` pages the same way [labels](#labels) do. When the connection's targets name any, a
sub-issue whose repository they do not cover is left out and counted in `withheld` instead, so nothing of an
out-of-scope issue is reported; the bound repository's own sub-issues are always shown. `github.sub-issues.add`,
`.remove`, and `.reprioritize` resolve the issue numbers they are given into the internal issue identifiers the
REST routes need, in the same request budget as the change. `github.sub-issues.reprioritize` takes exactly one
of `after_number` or `before_number`, looked up in the same repository as `sub_issue_number`; this is narrower
than GitHub's own cross-repository reordering, which Qatlas does not offer a way to name.

The token rights are listed under [Issues and comments](setup.md#issues-and-comments).

Source: the official REST documentation (<https://docs.github.com/en/rest/issues/sub-issues>,
`X-GitHub-Api-Version: 2022-11-28`): List sub-issues, Add a sub-issue, Remove a sub-issue, and Reprioritize a
sub-issue are stable, generally available REST endpoints, not a preview feature.

## Issue dependencies

`github.issue-dependencies.list` reads both directions of one issue's dependencies: the issues that block it
and the issues it blocks. `github.issue-dependencies.add` records that one issue is blocked by another and needs
confirmation; `github.issue-dependencies.remove` detaches one blocked-by relationship and needs confirmation as
well, but, like removing a sub-issue, only detaches the relationship and deletes neither issue, so it is not
listed-only. GitHub exposes no route to add or remove a "blocking" entry directly; every change is made from
the blocked issue's own blocked-by list, and the blocking direction is only ever read. The blocking issue may
live in another repository, named by `blocking_issue_repository` (as `OWNER/REPO`), which must lie inside the
connection's targets as well, checked before any credential is resolved.

| Tool | Does |
| --- | --- |
| `github.issue-dependencies.list` | lists the issues blocking one issue and the issues it blocks |
| `github.issue-dependencies.add` | records that one issue is blocked by another |
| `github.issue-dependencies.remove` | detaches one blocked-by relationship |

`github.issue-dependencies.list` pages both directions together with the same page and page size, so a single
cursor advances both, which is narrower than paging each direction on its own. It withholds a dependency outside
the targets the way `github.sub-issues.list` withholds a sub-issue, counted across both directions.
`github.issue-dependencies.add` and `.remove` resolve the blocking issue's number into its internal identifier
the way the sub-issue tools do.

The token rights are listed under [Issues and comments](setup.md#issues-and-comments).

Source: the official REST documentation (<https://docs.github.com/en/rest/issues/issue-dependencies>,
`X-GitHub-Api-Version: 2022-11-28`): List issues blocked by, List issues blocking, and Add and Remove a
blocked-by dependency are stable, generally available REST endpoints, not a preview feature.

## Issue events, timeline, and assignees

| Tool | Does |
| --- | --- |
| `github.issue-events.list` | lists the events of one issue by `number`, or, without `number`, of every issue of the repository |
| `github.issue-timeline.list` | lists the timeline of one issue by `number` |
| `github.assignees.list` | lists the users that may be assigned in the repository |
| `github.assignees.check` | tells whether one `assignee` login may be assigned |

All four read and change nothing. Each lists one bounded batch, oldest first, paged by `limit` and `cursor` the same
way [labels](#labels) are. The only other filter GitHub offers is `exclude` on the timeline: up to 50 event types by
their lower-case GitHub name (such as `commented`), sent as one comma-separated list. A cursor is bound to the tool,
the repository, the issue, and, for the timeline, the `exclude` list; GitHub decides what it leaves out. GitHub treats a pull request as an issue on these routes, so a pull request number is
accepted; the route always stays inside the repository the call names.

An event reports its `event` type, `actor`, `created_at`, `commit_id`, and the members of its type: `label`,
`assignee`, `assigner`, `review_requester`, `requested_reviewer`, `requested_team`, `dismissed_review`,
`milestone`, `project_card`, `rename`, `lock_reason`, `author_association`, `performed_via_github_app`, `intent`
(an agent's `rationale`, cut at 1000 characters, and `confidence`; only while GitHub's issue suggestions are on),
`issue_type` and `prev_issue_type` (`id`, `name`, `color`), and, for sub-issue, parent-issue, and dependency events,
`sub_issue`, `parent_issue`, `blocked_by`, and `blocking`; its REST addresses (the event's `url`, `issue_url`, and
`pull_request_url`) sit in `links`. The repository-wide list adds the `issue` of each event, as an entry of the
[sub-issue list](#sub-issues) plus `is_pull_request` and, for a pull request, its `pull_request` members. The timeline adds the members of the types only it carries:
comments and reviews (`body`, `user`, `reactions`, `state`, `submitted_at`), cross-references (`source`), commits
(`sha`, `author`, `committer`, `message`, `tree`, `parents`, `verification`), line comments and commit comments
(`line_comments`, which also report `is_copilot_code_review` and `copilot_code_review_sources`, and
`commit_comments`), the `minimized` and `pin` state of a comment, and `state_reason`. Event types are an open set: an event of a type Qatlas
does not know, or of an unexpected shape, keeps its `event` type, `id`, `node_id`, and `created_at`, and whatever
it shares with the known types, never a raw copy.

Texts are untrusted data and cut: comment, review, and line comment bodies and the dismissal message at 4000
characters, commit messages at 4096, with `*_truncated` saying so. The rendered `body_html` and `body_text`
variants and the `_links` member are left out; the `pull_request` member of an issue is reported only as
`is_pull_request`.

Objects outside the connection's targets, or in an excluded repository, show only identifiers. The issue of a
sub-issue, parent-issue, or dependency event shows `number`, `title`, `state`, `state_reason`, `repository`, and
`issue_type` inside the targets, with `title` untrusted data; outside them it keeps `number` and the `id`, `node_id`,
and `full_name` of `repository`, with `withheld`, and when its repository cannot be told only `withheld`. A cross-referenced
issue of such a repository keeps its `number`, `repository`, and `is_pull_request` and sets `withheld` on its
`source`; when its repository cannot be told, `source` holds `withheld` alone. A commit of another repository
keeps `commit_id` and, in `commit_repository`, its `OWNER/REPO`, but loses its address; inside the targets the
address stays in `links.commit_url`. Commit comments and commits of a pull request timeline are shown as GitHub
delivers them for the pull request.

`github.assignees.check` answers `assignable: true` for GitHub's 204 and `assignable: false` for its 404, as a result
and not as an error. GitHub answers 404 as well for a repository the token cannot see, so the two are not told
apart. `assignee` is checked locally as a login: letters, digits, `-`, and `_`, so a bot login with a `[bot]`
suffix is refused. The token rights are listed under [Issues and comments](setup.md#issues-and-comments).

Source: the official REST documentation (<https://docs.github.com/en/rest/issues/events>,
<https://docs.github.com/en/rest/issues/timeline>, <https://docs.github.com/en/rest/issues/assignees>,
`X-GitHub-Api-Version: 2022-11-28`), schemas `issue-event`, `issue-event-for-issue`, `timeline-issue-events`, and
`simple-user`.

## Issue types

`github.issue-types.list` reads every issue type an organization declares, or, with `repository`, the issue types
one repository offers, which is the only route for a repository of a user account. Give `owner` or `repository`,
never both. `owner` (as `orgs/LOGIN`) is checked the same broad way `github.repositories.list` checks its own
owner argument: an explicit owner target, a repository target of that organization, or a connection without
targets allow the call; a connection whose targets name only a project, or only a different organization,
refuses it as an invalid request before any credential is resolved, and a user owner is refused. `repository`
(as `OWNER/REPO`) is checked like every other repository tool, before any credential is resolved. A repository
read goes through GraphQL and reports `node_id`, `name`, `description`, `color` in lower case, and `is_enabled`
only: GraphQL names no numeric `id` and no timestamps for an issue type, so they are left out, and
`IssueType.pinnedFields` is not read.

`github.issues.list`, `github.issues.get`, `github.issues.search`, the issue changes, `github.sub-issues.list`,
and `github.issue-dependencies.list` name an issue's type as `issue_type`, by the name `github.issue-types.list`
reports; every tool that answers GitHub's issue in full carries the type object beside it as
`issue_type_detail`. `github.issues.update` sets an issue's type with its optional `type` argument, or removes it
with `""`. GitHub silently drops a type change from a token without push access to the repository rather than
refusing it, so the answer shows the type GitHub kept.

Defining, enabling, or disabling an organization's issue types (`POST`/`PUT`/`DELETE
/orgs/{org}/issue-types`) is organization administration, out of this provider's scope; it is not offered.

The token rights are listed under [Issues and comments](setup.md#issues-and-comments).

Source: the official REST documentation and the OpenAPI description that backs it
(<https://docs.github.com/en/rest/orgs/issue-types>, <https://github.com/github/rest-api-description>,
`X-GitHub-Api-Version: 2022-11-28`): "List issue types for an organization" (`GET /orgs/{org}/issue-types`) is
a stable, generally available REST endpoint, not a preview feature, returning every issue type as a plain
array with no pagination parameters of its own; "Update an issue" (`PATCH /repos/{owner}/{repo}/issues/{issue_number}`)
documents its `type` request body property as `null`, a plain type-name string, or an object with metadata Qatlas
does not send (see [Issue fields](#issue-fields)), and returns the resulting `type` as a full object. The
repository read uses `Repository.issueTypes` of the GraphQL reference
(<https://docs.github.com/en/graphql/reference/repos>, <https://docs.github.com/en/graphql/reference/issues>),
which the REST reference has no counterpart for.

## Issue fields

Issue fields belong to an organization or a user account and apply to every repository of it.
`github.issue-fields.list` reads one bounded batch of the fields of a repository, or, with `organization` or `owner`
(`users/LOGIN` or `orgs/LOGIN`) instead, directly of an owner. Exactly one of the three is required; a repository
call is checked the way every other repository tool is, and the two others the same broad way
`github.issue-types.list` checks its own owner argument. GitHub answers a token without the organization read
right with an empty organization list and no error; when a repository of the organization still has fields, the
tool fails with a permission error instead. `github.issue-fields.set` writes one or more field values on one issue
of a repository the connection allows, each named by the `field_id` (and, for a select field, the option's own
`id`) `github.issue-fields.list` reports; GitHub applies every value of one call as a single mutation.

| Tool | Does |
| --- | --- |
| `github.issue-fields.list` | lists the issue fields of a repository, an organization, or a user account |
| `github.issue-fields.create` | creates a field with its options; offered only where a connection's `tools` list names it |
| `github.issue-fields.update` | changes name, description, visibility, or options of a field; offered only where a connection's `tools` list names it |
| `github.issue-fields.set` | sets or clears one or more issue field values |

`create` and `update` need the owner as an owner target (`users/LOGIN` or `orgs/LOGIN`); a repository target is
not enough, and a connection without targets allows any owner. A user account must be the account behind the token,
since GitHub's `/user/issue-fields` routes always act on it. `update` reads the owner's fields first, so a field of
another owner cannot be changed. GitHub replaces the whole option list on a change and treats an option without its
id as a new one, so `update` takes every existing option by its `id` in `options`, except those
`remove_option_ids` names, and refuses anything else before the change. Issues lose the value of a removed option.
The order of `options` is the order of the field.

`github.issue-fields.set` does not send the `confidence`, `rationale`, and `suggest` properties of GitHub's
`IssueFieldCreateOrUpdateInput`: the official `github/github-mcp-server` (MIT) exposes them only behind its own
`update_issue_suggestions` GraphQL feature-flag context, an agent-suggestion workflow of that server's own, not
a capability GitHub documents as generally available to every token.

The token rights are listed under [Issues and comments](setup.md#issues-and-comments).

`create` and `update` use the REST routes (<https://docs.github.com/en/rest/users/issue-fields>,
<https://docs.github.com/en/rest/orgs/issue-fields>), since the GraphQL option input carries no id.

Source: GitHub's public GraphQL reference schema
(<https://docs.github.com/public/fpt/schema.docs.graphql>, the schema backing
<https://docs.github.com/en/graphql>): `Repository.issueFields`, `Organization.issueFields`,
`User.issueFields`, and the `setIssueFieldValue` mutation carry no `@preview` marker in this schema, the same stability signal
[Sub-issues](#sub-issues) and [Issue dependencies](#issue-dependencies) were checked by; they are not reachable
from the rendered pages under <https://docs.github.com/en/graphql/reference>, so this rests on the schema
alone, not on a rendered reference page.

## Reactions

`github.reactions.add` and `github.reactions.remove` react to one issue, one issue or pull request
conversation comment, or one pull request review line comment of the bound repository, with the account
behind the connection's token. The target is named by `kind` and a numeric `id`:

| `kind` | `id` | Addresses |
| --- | --- | --- |
| `issue` | an issue or pull request number | an issue, or a pull request's own conversation as a whole, since a pull request conversation is an issue for GitHub's reaction routes |
| `issue_comment` | the numeric `database_id` `github.comments.list`, `.create`, `github.pull-request-comments.list`, and `.create` report | an issue comment or a pull request conversation comment alike |
| `review_comment` | the `id` `github.pull-request-review-comments.list` and `.reply` report | one pull request line comment |

Every `id` is addressed below the connection's bound repository, so an `id` of another repository, or one GitHub
does not hold, answers `not-found` before anything changes; unlike `github.comments.update` and `github.comments.delete`,
kind `issue_comment` accepts a pull request conversation comment, since GitHub keeps its reactions under the
same route as an issue comment's.

| Tool | Does |
| --- | --- |
| `github.reactions.add` | adds the account's reaction with one `content` |
| `github.reactions.remove` | removes the account's own reaction of one `content` |

`github.reactions.add` sends one `POST`, which GitHub itself answers idempotently: with the reaction newly
created, or with the one this account already held for this content, never a duplicate; `added` reports which
of the two happened. `github.reactions.remove` never accepts a reaction identifier from its caller, which
would risk deleting another account's reaction: it reads the account behind the connection's token, lists the
existing reactions of this `content`, and removes only the one this account left, when there is one; a
reaction of another account is never touched.

GitHub keeps a reaction under the resource it reacts to rather than a scope of its own, so reacting needs the
same scope as writing that resource; see [Issues and comments](setup.md#issues-and-comments).

## Copilot assignments

`github.copilot-assignments.create` assigns the Copilot coding agent to one issue of the bound repository and
keeps the other assignees. It first reads the issue and the actors the repository lists as assignable, all in the
bound repository. `rationale` and `confidence` record why Copilot was chosen and must be named together;
`is_suggestion=true` then records only a pending assignment that does not start the agent and excludes `base_ref`
and `custom_instructions`. Without any of the three intent fields the plain assignment is sent. Where Copilot is
not among the assignable actors (no Copilot license with the coding agent, or the agent is not enabled for the
repository) the call fails as `permission` with that reason and changes nothing; an issue that the repository
does not hold is `not-found`. The tool is non-idempotent: a repeated call asks the agent again. It does not wait
for what Copilot does afterwards.

It covers the official tools `assign_copilot_to_issue` and `assign_copilot_to_issue_with_intent` of the GitHub MCP
server (MIT, `pkg/github/copilot.go` at commit 85598ba) in one tool per operation. Unlike the official assignment
tools it does not poll for the pull request the agent opens later.

Both Copilot tools, this one and [`github.copilot-reviews.request`](pull-requests.md#copilot-reviews), need a user
token, never a GitHub App installation token; the rights are listed under [Issues and comments](setup.md#issues-and-comments).

Sources: <https://docs.github.com/en/copilot/how-tos/use-copilot-agents/cloud-agent/use-cloud-agent-via-the-api> (user
token only, and the check of Copilot among the repository's `suggestedActors`).

---
description: >
  Describes the GitHub pull request tools: pull request reads and changes, the listed-only merge and its conflicts, auto-merge, pull request search, Copilot reviews, the checks of a commit with waiting for them, and the check runs, annotations, and check suites of a commit, and its commit statuses, read and set (setting is listed-only).
type: knowledge
edit: shared
created: 2026-10-22
updated: 2026-11-30
---

# GitHub pull requests

The pull request tools of the [GitHub provider](README.md). Every tool takes `repository` as described under
[the target of a call](README.md#the-target-of-a-call); a change needs the confirmation described under
[confirmed changes](README.md#confirmed-changes).

## Pull requests

GitHub's project items and its issue and comment tools still see a pull request only as an item, or refuse
its number as an `invalid-request`; the tools of this section read, create, change, close, reopen, and merge
the pull requests of a repository themselves. Reviewing a pull request, commenting on its conversation, and
line comments are a separate group of tools, described under
[Pull request reviews and comments](pull-request-reviews.md#pull-request-reviews-and-comments). The nine reads are offered by the not-recommended setup profile `pull-requests`; the not-recommended
profile `pull-requests-operator` adds the changes, described under [Changes](#changes) below, and turning off
auto-merge, but never the merge, described under [Merge and conflicts](#merge-and-conflicts), nor enabling
auto-merge, described under [Auto-merge](#auto-merge): each is offered only where a connection's `tools` list
names `github.pull-requests.merge` or `github.pull-request-auto-merge.enable`, because a merge into the wrong
repository's default branch is the costliest mistake there. Neither profile is offered by the recommended profile `read`. Every route lies
below the chosen repository; no tool accepts an owner or a free REST path.

| Tool | Does |
| --- | --- |
| `github.pull-requests.list` | lists pull requests |
| `github.pull-requests.get` | reads one pull request with its body, merge state, and reviewers |
| `github.pull-request-files.list` | lists its changed files with a bounded patch excerpt |
| `github.pull-request-commits.list` | lists its commits with their git commit data |
| `github.pull-request-diffs.get` | reads its unified diff, cut to at most 65536 bytes from its start |
| `github.pull-request-checks.list` | reads the check runs and the combined commit status at its head commit |
| `github.pull-request-checks.wait` | waits until those checks have finished |
| `github.commit-checks.list` | reads the check runs and the combined commit status of the commit a branch, tag, or SHA names |
| `github.commit-checks.wait` | waits until those checks have finished |

```yaml
connections:
  pull-reader:
    service: github
    credential: github-reader
    target: repos/octo-org/example
    tools: [github.pull-requests.list, github.pull-requests.get, github.pull-request-files.list,
      github.pull-request-commits.list, github.pull-request-diffs.get, github.pull-request-checks.list]
```

`github.pull-requests.list` filters by `state`, `base`, and `head` (a branch name, or `LOGIN:branch` for a fork)
and orders by `sort` and `direction`; without them it keeps GitHub's own order. `sort` and `direction` are
part of the cursor binding, so a continuation never pages in another order. Title, body, branch names, and
commit messages are untrusted data, and a list entry carries its body cut, with `body_truncated`.
`github.pull-requests.get` reports `mergeable` and `rebaseable` as absent while GitHub is still computing them. By default it
answers the flat members with the full body, without the account, detail, and address members, and the tools that
change a pull request or its reviewers answer only `number`, `state`, `draft`, `merged`, `head_sha`, `url`, and
`repository`; `full` answers the whole pull request, and `fields` picks members.

The pull request tools report the object behind a flat member as described under
[result objects](README.md#result-objects). The repositories of head and base are reported in full only where the
connection's targets admit them; a head from a fork outside the targets keeps only `id`, `node_id`, and
`full_name`. The repository's `temp_clone_token` is an access value and is never reported. Left out, with the
reason:

- `_links`, also of reviews and line comments: "`_links` repeats the addresses of the `*_url` members as `href`
  objects; those addresses are reported once, in `links`."
- Rendered body variants: "Rendered variants repeat the text field in another format and add no content."
- Accounts: "An account inside another object carries the fields GitHub's own REST answers give it; the full
  profile is read with the account tools."

`github.pull-request-files.list` reads the changed files with a patch excerpt of at most 4096 bytes, cut at a valid
character boundary, with `patch_truncated` when GitHub's patch held more; a file GitHub sends no patch for, such
as a binary file, carries none. `github.pull-request-commits.list` reports a commit's author as the linked
GitHub login when GitHub reports one, otherwise the commit's author name; the message is untrusted data. The git
commit's message, verification payload, and signature are cut at 4096 characters, each with a marker.
`github.pull-request-diffs.get` reads the unified diff through GitHub's diff media type, from its start, up to
the hard limit of 65536 bytes; `truncated` says when the diff held more. None of the three is ever read
unbounded.

`github.pull-request-checks.list` reads the pull request to resolve its head commit, then the check runs (the
GitHub Checks API, which Actions and most third-party CI systems report through) and the combined legacy commit
status (the older Status API) at that commit, and merges them into one compact list; a legacy status is mapped
into the same vocabulary, with `pending` becoming `in_progress` without a conclusion. The check runs and the
statuses are also read in full, beside the merged list, and answered with `full` or `fields`; by default the
answer holds `number`, `head_sha`, `checks`, `overall`, `truncated`, and `repository`. `overall` summarises the merged list:
`pending` while a check still runs, `failure` once a finished check did not succeed, `success` when every one
did, and `none` when nothing reported a check for the commit. `truncated` says when GitHub held more than the
100 check runs or 100 statuses read per call.

The filters `check_name`, `status`, `filter`, and `app_id` act on the check runs only, in the one check run
request; the commit statuses have no filter and are always read whole. With a filter set, `overall` covers the
filtered check runs and every status, so a filter that leaves out a failing check run also leaves out its
failure.

### Waiting for the checks

`github.pull-request-checks.wait` reads what `github.pull-request-checks.list` reads, with its rights and risk and
without its filters, until the checks at one head commit have finished. `result` says how it ended:

| `result` | When |
| --- | --- |
| `pass` | every check finished and none failed; `success`, `neutral`, and `skipped` count as passed |
| `fail` | a finished check did not succeed, whatever its other conclusion, or a status is `failure` or `error`; it ends the wait at once, while other checks still run |
| `none` | three polls in a row found no check, since a check appears some seconds after a push; never while a check the base branch requires is missing, and never when the call names the check it waits for (see Checks of a commit) |
| `timeout` | the limit passed |
| `pending` | only the broker: the 50 seconds of one call passed |
| `head-changed` | the pull request moved to another head commit, reported as `current_head_sha`; no check of either run is reported |

A check counts only once it reports its completion: the status `completed`, or both a conclusion and an end,
since GitHub can keep reporting a finished run as `in_progress`. `overall` follows the same rule, and the
reported `status` stays as GitHub sent it. When a ruleset of the base branch has a
`required_status_checks` rule, the wait reads the rules once per call (`github.branch-rules.get`, all pages) and
waits until every required context exists at the head commit, as a check run of that name or a commit status of
that context. Until then it answers neither `none` nor `pass`, and ends at the limit as `pending` (broker) or
`timeout` (`qconnect wait`); `fail` still ends it at once. Only rulesets count, not the classic branch protection,
which needs administrator rights to read. Names are matched as reported, not by the integration that reports
them. A required check that never runs for this commit, for example through a path filter, keeps the wait until
the limit, as GitHub blocks the merge then too. If the rules cannot be read (missing right, rate limit, any
other failure), the wait behaves as without rules. The awaited commit is `head_sha`, a full SHA, otherwise the
head at the start of the call; the answer names it, and an agent continues after `pending` with it, so a push
between two calls ends as `head-changed` instead of with the old run. A poll that fails for a moment
(connection, timeout, rate limit, server error) is repeated, up to five failures in a row, which end the call
with the last error; a refused token or a missing pull request ends it at once. Names and links are untrusted
data and never fetched. `truncated` says when GitHub held more than the 100 check runs or statuses read, and
`pass` then covers only those.

One loop serves two forms, polling every 20 seconds. Through MCP a call returns after at most 50 seconds, below
the 60 seconds of an invoke, and an agent without a shell calls it again. With a shell, `qconnect wait
github.pull-request-checks.wait --arg number=42` waits for the end in one command, up to its `--timeout`, and
names the result in its exit code; the description of the tool names it as the preferred way.

### Checks of a commit

`github.commit-checks.list` and `github.commit-checks.wait` read and await the checks of any commit, such as the
default branch after a merge, the way the two pull request tools do at a head commit, with their rights, risk,
filters, evaluation, and loop. `ref` names a branch, a tag, or a commit SHA. Each call resolves it once, at its
start, to the commit it answers as `sha`, and reads only that commit afterwards, so a branch that moves on
while the wait runs is not followed and `head-changed` does not occur; an agent continues after `pending` with
that `sha` as `ref`. The list answers `ref` and `sha` instead of `number` and `head_sha`; its `sha` is also the
commit of the combined status. A `ref` GitHub does not hold ends as `not-found`. `qconnect wait
github.commit-checks.wait --arg ref=main` waits for the end in one command.

A wait with `check_name` or `app_id` names the check runs it expects, because a check can appear only after
other runs, and it waits until a check run matching the filter exists on the commit. Until then it answers
neither `none` nor `pass`, even when a commit status succeeded, and it ends at the limit as `pending` (broker) or
`timeout` (`qconnect wait`). Once such a check run exists, the evaluation above applies, and a failed check or
status still ends the wait as `fail` at once. Without these filters, a `ref` that names a branch whose rulesets
require status checks is waited for as described for pull requests, with that branch as the target; a tag or a
commit SHA has no target branch, so `none` stays as described there. With `check_name` or `app_id`, only the
named check run is expected, because the filter hides the required checks.

### Commit statuses

| Tool | Does |
| --- | --- |
| `github.commit-statuses.list` | lists the commit statuses of a branch, tag, or commit, newest first |
| `github.commit-statuses.get-combined` | reads the combined state of a branch, tag, or commit with the latest status of each context |
| `github.commit-statuses.create` | sets one status on a commit; offered only where a connection's `tools` list names it |

The not-recommended profile `checks` offers the two reads. `github.commit-statuses.create` is listed-only and needs a
confirmation on every call, because a status can satisfy the required checks of a branch protection, and each call adds
another status. In the reads, `ref` names a
branch, a tag, or a commit SHA, and both page with `limit` and `cursor`; GitHub has no `sort` or `state` filter
for them. The combined read adds the repository GitHub reports as `repository_detail`. Contexts, descriptions,
and addresses are untrusted data and no address is fetched.

### Check runs, annotations, and check suites

| Tool | Does |
| --- | --- |
| `github.check-runs.list` | lists the check runs of a branch, tag, or commit |
| `github.check-runs.get` | reads one check run |
| `github.check-annotations.list` | lists the annotations of one check run |
| `github.check-suites.list` | lists the check suites of a branch, tag, or commit |
| `github.check-suite-runs.list` | lists the check runs of one check suite |

The not-recommended profile `checks` offers the five reads and the two commit status reads; the recommended profile `read` does not. Unlike
`github.pull-request-checks.list`, they read the Checks API alone, name no pull request, and page with `limit` and
`cursor`. `github.check-runs.list` and `github.check-suite-runs.list` return only the latest check run of each
name unless `filter` is `all`. The output, app, pull requests, and deployment of a check run, and the app, head
commit, and pull requests of a check suite, are reported as GitHub describes them; names, titles, output
texts, annotations, and addresses are untrusted data, cut with a marker, and no address is fetched.

GitHub scopes a check run or check suite identifier below the repository of the request, but its answer is the
only place that names the repository. `github.check-runs.get` and `github.check-annotations.list` therefore
require the REST address of the check run to name the chosen repository, and `github.check-suite-runs.list` the
full name of the check suite; the annotations and the check runs are requested only after that read. An answer
that names another repository, or none, ends as `invalid-provider-response` without any of its values.

A refused read ends as `permission`, naming the rights of the [setup](setup.md#pull-requests); GitHub's 422 ends
as `invalid-request`. Creating, changing, or rerequesting a check run, rerequesting a check suite, and a check
suite's settings are open to a GitHub App only; GitHub refuses them to the token of a connection, so no tool
offers them.

### Changes

| Tool | Does |
| --- | --- |
| `github.pull-requests.create` | opens one pull request |
| `github.pull-requests.update` | changes the given fields, marks it ready for review or a draft; left-out fields stay |
| `github.pull-requests.close` | closes it without merging; a pull request already closed, merged or not, is left as it is |
| `github.pull-requests.reopen` | opens a closed pull request again; a merged one is refused |
| `github.pull-request-branches.update` | merges the base branch into the head branch while the head is still a given commit |

The `head` of `github.pull-requests.create` may name a fork as `LOGIN:branch` only where the connection admits the
repository of that login under the name of the bound repository, as for the sides of a comparison; any other source
is refused before a credential is resolved.

`head_repo` (`OWNER/REPO`) names the repository of the head branch for a pull request between two repositories of
one organization. It must have the same owner as the bound repository and lie within the connection's targets and
exclusions, and a `LOGIN:branch` head must name that owner.

`issue` turns an existing issue of the repository into the pull request, which takes the issue's title, body,
and comments. It replaces `title` and `body`, so neither may be given with it, and it cannot be undone.

`github.pull-requests.create` and `github.pull-requests.update` write `title` and `body` through REST, exactly
as the issue tools do. `github.pull-requests.update` writes a
`draft` change through a separate GraphQL mutation, `markPullRequestReadyForReview` or
`convertPullRequestToDraft`, because GitHub's REST route has no field for it; when both a REST field and
`draft` are given, the REST change is sent first, then the draft change, and the pull request is read once
more only then, so the answer never reports a draft state the REST answer could not have known about.
`github.pull-requests.close` and `github.pull-requests.reopen` read the pull request first: a repeated call on
a pull request already in the state asked for changes nothing and is success, like the issue tools; reopening
a pull request GitHub reports as merged is refused before a request is sent, because GitHub has no way to
reopen a merged pull request.

`github.pull-request-branches.update` requires `expected_head_sha`, the pull request's current head commit as
`github.pull-requests.get` reports it, so a head that changed since it was last read is never merged into
blindly; GitHub queues the merge of the base branch into the head branch and answers `accepted: true` before
it finishes, so the new head commit shows up only on a later read. A stale `expected_head_sha` is refused
without queuing anything.

### Merge and conflicts

`github.pull-requests.merge` merges one pull request with a REST `PUT`. It is high risk, on the scale of the
[listed-only workflow maintenance tools](actions.md#workflow-maintenance-and-actions-administration): a connection
offers it only while its `tools` list names it, whatever its `effects`, and no profile a new connection
starts with, recommended or not, may select it.

| Tool | Does |
| --- | --- |
| `github.pull-requests.merge` | merges one pull request; offered only where a connection's `tools` list names it |

`sha` is required: the pull request's current head commit, exactly as `github.pull-requests.get` reports it.
Qatlas reads the pull request first. Already merged with exactly that head commit is success without another
request, so a repeated merge with the same `sha` never fails; already merged with a different head commit is
refused as `invalid-request`, naming both commits. Otherwise Qatlas sends the merge exactly once and never
retries it:

- **409 Conflict** means GitHub compared `sha` against a head that changed since it was read. Qatlas reads
  the pull request again to name its now-current head and refuses as `invalid-request`, naming the expected
  and the current commit, so the next call can read the pull request again and merge with the head it now
  has, or accept it and merge again.
- **405 Method Not Allowed** means GitHub cannot merge the pull request in its current state, for example
  branch protection, a missing required review, or a failing check. Qatlas answers `provider-error` with that
  reason; the merge is never repeated automatically, since GitHub's decision only changes once whatever
  blocks the merge is resolved.

```yaml
connections:
  pull-operator:
    service: github
    credential: github-operator
    target: repos/octo-org/example
    tools: [github.pull-requests.list, github.pull-requests.get, github.pull-request-files.list,
      github.pull-request-commits.list, github.pull-request-diffs.get, github.pull-request-checks.list,
      github.pull-requests.create, github.pull-requests.update, github.pull-requests.close,
      github.pull-requests.reopen, github.pull-request-branches.update]
  pull-merger:
    service: github
    credential: github-operator
    target: repos/octo-org/example
    tools: [github.pull-requests.get, github.pull-requests.merge]
```

`pull-operator` never offers the merge, whatever its effects, because its `tools` list does not name it;
`pull-merger` offers only the read `github.pull-requests.get` and the merge, so a caller reads the current head
commit and merges with it in two calls on the same connection.

The token rights are listed under [Pull requests](setup.md#pull-requests).

### Auto-merge

Auto-merge lets GitHub merge a pull request once its required checks and reviews pass. GitHub offers it only
through GraphQL, so both tools send one mutation, `enablePullRequestAutoMerge` or
`disablePullRequestAutoMerge`, for the pull request's node id. Qatlas reads that id from the pull request in
the chosen repository, never from the caller, so a number that is not a pull request of that repository ends as
`not-found` before any mutation.

| Tool | Does |
| --- | --- |
| `github.pull-request-auto-merge.enable` | enables auto-merge on one open pull request; offered only where a connection's `tools` list names it |
| `github.pull-request-auto-merge.disable` | disables auto-merge on one pull request; a pull request without auto-merge is left as it is |

`github.pull-request-auto-merge.enable` is listed-only like the merge, since it schedules a merge that no later
confirmation guards, and no profile selects it. It requires `number`, `expected_head_sha` (the full head commit,
as `github.pull-requests.get` reports it), and `merge_method` (`merge`, `squash`, or `rebase`; there is no
default). `commit_title` (1 to 256 characters) and `commit_message` (at most 65536 characters) are optional
and bounded like the merge's. A pull request that is closed or merged, or whose head differs from
`expected_head_sha`, is refused as `invalid-request` without a mutation; Qatlas also passes the head to GitHub
as `expectedHeadOid`, so a head that moves between the read and the mutation is refused by GitHub, and Qatlas
answers `invalid-request` naming the expected and the current commit. The window between that read and the
mutation is a documented limit. Branch protection and required checks stay GitHub's to enforce.

Auto-merge must be allowed in the repository (`allow_auto_merge`, see
[repository settings](repositories.md#repository-settings)). Otherwise GitHub refuses, and Qatlas answers `provider-error` that
auto-merge is not allowed in the repository, without GitHub's text. A pull request that is already ready to
merge cannot wait for anything; GitHub refuses it and Qatlas says to merge it instead. Every other refusal is
`provider-error` "GitHub rejected the change"; GitHub's own text stays in the diagnostic marked as untrusted
provider data and is never part of Qatlas' message.

`github.pull-request-auto-merge.disable` reads the pull request first and sends no mutation when auto-merge is
already off, so a repeated call is success. Both tools answer `number`, `auto_merge`, and, while it is on,
`merge_method`; no pull request content.

Each mutation is sent exactly once and never repeated. A timeout, a dropped connection, a 5xx answer, or an
unreadable answer is reported as an unclear outcome: the change may have been applied, so read the pull request
with `github.pull-requests.get` (`auto_merge`) before trying again.

```yaml
connections:
  pull-auto-merger:
    service: github
    credential: github-operator
    target: repos/octo-org/example
    tools: [github.pull-requests.get, github.pull-request-auto-merge.enable,
      github.pull-request-auto-merge.disable]
```

## Pull request search

`github.pull-requests.search` searches pull requests, never plain issues: it forces `is:pr` ahead of `terms`, next
to the target qualifiers described under [Search](search.md). It takes the filters of
[issue search](issues.md#issue-search) as arguments of their own, never part of `terms`, and binds them to the
cursor. With `advanced_search` or `search_type` set, GitHub reads the query differently, so every match is also
checked against the connection's targets, and an answer outside them is refused as an invalid response. With
`text_matches` set, GitHub reports where the terms matched; those fragments are untrusted data, cut and never
fetched. A match reports the members of an issue search match, and the pull request's merge time and its diff and
patch addresses in `links`.

## Copilot reviews

`github.copilot-reviews.request` requests Copilot as reviewer of one pull request of the bound repository and
answers with the pull request as `github.pull-requests.get` reports it. It is idempotent: requesting again
leaves Copilot requested. It does not wait for what Copilot does afterwards. GitHub answers a missing write
access with `permission`, and a request it rejects with an error that names the license or the repository
setting as the likely reason.

It covers the official tool `request_copilot_review` of the GitHub MCP server (MIT, `pkg/github/copilot.go` at
commit 85598ba). It needs a user token, never a GitHub App installation token, like the
[Copilot assignment](issues.md#copilot-assignments); the rights are listed under [Pull requests](setup.md#pull-requests).

Source: <https://docs.github.com/en/rest/pulls/review-requests>.

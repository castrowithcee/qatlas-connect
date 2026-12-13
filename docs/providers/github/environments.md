---
description: >
  Describes the GitHub environment and deployment tools: reading environments, the listed-only set and delete with their plan limits and reviewers, the deployment branch policies and protection rules of an environment, creating and deleting deployments, and reading deployments with their statuses and setting a status.
type: knowledge
edit: shared
created: 2026-11-10
updated: 2026-12-05
---

# GitHub environments and deployments

The environment and deployment tools of the [GitHub provider](README.md), in the tool group Actions. Every tool
takes `repository` as described under [the target of a call](README.md#the-target-of-a-call).

| Tool | Does |
| --- | --- |
| `github.environments.list` | lists the deployment environments of a repository with their protection rules |
| `github.environments.get` | reads one environment by name |
| `github.environments.set` | creates an environment or replaces its protection settings; listed-only |
| `github.environments.delete` | deletes an environment with its secrets and variables; listed-only |
| `github.deployment-branch-policies.list` | lists the branch and tag patterns of one environment |
| `github.deployment-branch-policies.create` | adds one pattern to an environment |
| `github.deployment-branch-policies.update` | changes the pattern of one policy; its type stays |
| `github.deployment-branch-policies.delete` | deletes one pattern; listed-only |
| `github.deployment-protection-rules.list` | lists the custom protection rules (GitHub Apps) of one environment |
| `github.deployment-protection-rules.get` | reads one custom protection rule |
| `github.deployment-protection-rules.delete` | disables one custom protection rule; listed-only |
| `github.deployments.list` | lists the deployments of a repository, by `sha`, `ref`, `task`, or `environment` |
| `github.deployments.get` | reads one deployment |
| `github.deployments.create` | creates one deployment of a ref; listed-only |
| `github.deployments.delete` | deletes one inactive deployment; listed-only |
| `github.deployment-statuses.list` | lists the statuses of one deployment |
| `github.deployment-statuses.get` | reads one status of a deployment |
| `github.deployment-statuses.create` | sets one status on a deployment; listed-only |

`environment` names the environment; GitHub matches it without regard to case, and a `/` in it stays part of
the name. No profile selects these tools. A connection that selects by `effects` offers the reads and the pattern
create and update; `github.environments.set` and the three deletes need their name in the connection's `tools`
list, because an environment and its rules decide who must approve a deployment and which branches may deploy.
`github.deployments.create`, `github.deployments.delete`, and `github.deployment-statuses.create` need theirs
too, because a deployment starts a release in other systems and a status can satisfy a branch rule that requires
a successful deployment.

**Plan.** Environments of a private or internal repository need GitHub Pro, Team, or Enterprise, and on Free,
Pro, or Team a wait timer and reviewers apply only to a public repository. GitHub answers a repository whose plan
lacks them like a missing or refused resource, without telling the two apart, so the not-found, permission, and
rejection messages of these tools name the plan as a possible cause.

**Setting an environment.** `github.environments.set` needs `wait_timer` (minutes, 0 for none),
`prevent_self_review`, `reviewers`, and `deployment_branch_policy` (`all`, `protected`, or `custom`) in every
call, since GitHub does not document that a value left out keeps its current value. To change one value, read
the environment first and send the others as they are. `reviewers` holds at most six `{type, name}` entries:
`User` with a login, or `Team` with the slug of a team of the organization that owns the repository; numeric
identifiers are not accepted. Qatlas reads every reviewer from GitHub first and refuses an unknown login, an
account that is not a user, and a team its organization does not hold, before anything is changed; a user
whose `users/LOGIN` a connection excludes is refused before any request. Setting reviewers, or clearing them
with `[]`, changes who must approve a deployment.

The answer names a reviewer as `user` or `team` by its `type`, where GitHub uses one `reviewer` member for both.
A missing `deployment_branch_policy` means any branch may deploy.

**Deleting an environment** removes it permanently with its secrets, variables, protection rules, and deployment
branch policies; no other tool reads or restores them.

**Deployment branch policies** apply only while the environment's `deployment_branch_policy` is `custom`;
otherwise GitHub answers them as not found, and the message says so. A pattern follows Ruby's `File.fnmatch`,
and `*` does not match `/`. GitHub answers a pattern the environment already holds with a redirect, which
Qatlas does not follow; it refuses the call, and nothing is created.

**Deployment protection rules** are only the custom rules of GitHub Apps; wait timers and reviewers are part of the
environment. Their answer names no repository, so the route below the environment binds them. Disabling one reads
it first; between that read and the delete, the rule may still change. Enabling a rule and listing the apps that
could provide one are not offered.

**Deployments and their statuses.** The only tools that write a deployment status or a commit status are
listed-only and confirmed on every call, so a status of another system cannot vouch for a check that never ran
unless a connection names the tool.

**Creating a deployment.** `github.deployments.create` needs `ref` (a branch, a tag, or a SHA) and takes
`environment` (GitHub's default is `production`), `task` (`deploy`), `description` (at most 140 characters),
`payload`, `transient_environment`, and `production_environment`. It offers neither `required_contexts` nor
`auto_merge`: GitHub checks that every required status of the ref passes, and the default branch is never merged
into the ref. `payload` is text, sent to GitHub as it is and never interpreted; an answer shows it as compact JSON
text cut at 1000 characters. The answer's `state` is one of three. `created` carries the deployment. `accepted`
means GitHub accepted the request and shows no deployment. `conflict` means GitHub refused it in the current
state, for example a failing required status or a merge conflict, and created nothing; it is a result, not an
error. The default answer holds `state`, `id`, `sha`, `ref`, `task`, `environment`, and `repository`; `full`
or `fields` adds the rest. A ref GitHub does not find, or another invalid argument, ends as a rejected request.
A repeated call creates a second deployment.

**Setting a deployment status.** `github.deployment-statuses.create` needs `deployment_id` and `state` (`error`,
`failure`, `inactive`, `in_progress`, `queued`, `pending`, or `success`) and takes `description` (at most 140
characters), `environment`, `environment_url`, `log_url` (http or https addresses of at most 2048 characters,
stored by GitHub and never fetched), and `auto_inactive`. It does not offer GitHub's deprecated `target_url`. The
deployment is read first, and nothing is sent when it is missing or belongs to another repository. The answer is
the new status in the shape of `github.deployment-statuses.get`. The request is sent once and never repeated: after
an unclear outcome the status may exist, and a repeated call adds another one.

**Deleting a deployment.** `github.deployments.delete` reads the deployment of the bound repository first and
sends nothing when it is missing or belongs to another repository. GitHub deletes only inactive deployments and
refuses the active deployment of an environment, which the message says.

Approving or rejecting the pending deployments of a run is a separate listed-only tool, described under
[approval gates](actions-maintenance.md#approval-gates).

Every change needs confirmation, is sent once, and reports an unclear outcome instead of repeating it. The
token rights are listed under [GitHub Actions](setup.md#github-actions).

---
description: >
  Describes the n8n workflow and execution tools: their profiles, the retry contract every changing tool
  follows, what a workflow update replaces and accepts, workflow creation under a project, folder, or
  workflow restriction, pagination and cursors, and the bounded error of a failed execution.
type: knowledge
edit: shared
created: 2026-09-27
updated: 2026-12-26
---

# n8n workflows and executions

Configuration, targets, error classes, and cross-group limits are in [README.md](README.md).

## Profiles

The tools `n8n.workflows.list`, `n8n.workflows.get`, `n8n.executions.list`, and `n8n.executions.get` only
read, are safe, and need no confirmation. `n8n.workflows.create`, `.update`, `.activate`, `.deactivate` and
`n8n.executions.retry`, `.stop` each change the bound instance: every one needs its own confirmation
(`confirm: true` on the invoke request), sends exactly one changing request, and is never retried by Qatlas
itself; see below. That confirmation is required on every call regardless of the profile a connection was set
up with: the terminal editor starts a new connection on the setup profile `read`, which offers only the four
read tools; `manage` additionally offers the six change tools.

## Reading workflows

`n8n.workflows.list` is no summary: each listed workflow carries what `n8n.workflows.get` reports, as far as
n8n sends it in its list. The withheld node parameters below apply to every node of both, including those of
the active version. `continueOnFail` of a node is deprecated in n8n and not returned; `onError` carries the same
information. The project of a share that is not reachable (outside the connection's project allow-list, or
excluded) is reported by its identifier only; a workflow shared into a reachable project stays readable, see
[Exclusions](README.md#exclusions).

`parent_folder` is the folder of a workflow: `id` and `name` (untrusted data), or `top_level`. It is absent when
n8n reports none, as older instances do. `get` reports it whenever n8n does; `list` asks for it only with
`include_folder`, so that a call without it also works on an older instance. A folder belongs to the owning
project: its `name` is given out only when that project is known to be reachable and the folder lies inside the
[folder boundary](README.md#folders); otherwise only the `id`.

## Changes and their retry contract

Every change tool of every group needs its own confirmation and sends exactly one request that can change
n8n's state. A failure of that request that could still mean it reached n8n, a timeout, a connection reset, a
5xx, or an unreadable answer, is reported with "this change may have taken effect, read the current state
before repeating it" instead of being retried; Qatlas never repeats a changing request by itself. A 401 or 403
before that request is sent is classified `auth` or `permission` the same way every read is.

`workflows.update` is a full `PUT` replacement of `name`, `nodes`, `connections`, and `settings`, exactly as
n8n's own `updateWorkflow` endpoint is: a field left out is not kept, it is cleared. The folder is the
exception: without `parent_folder_id` none is sent and the workflow stays where it is; a folder ID moves it and
`null` moves it to the top level. On a connection with a project target or exclusion the move is refused unless
the project that owns the workflow is known and reachable; a workflow only shared into a reachable project can be
updated but not moved. An answer naming another folder is reported as an effect that may have taken
place. An answer naming no folder carries `folder_notice`: the move is not confirmed. It never changes the
`active` state; `workflows.activate` and `workflows.deactivate` own that instead. When the workflow being
updated is currently active, n8n republishes the new content live unless `publish_if_active` is set to
`false`, in which case the change is saved as a draft on the still-live version; either way the `active`
flag itself is unaffected.

A node's `credentials` only ever carry the `id`/`name` reference pair, the same shape a workflow read already
reports; this provider never accepts anything else of a credential, and does not check the reference against this
connection's targets or exclusions.
`settings` accepts the subset of n8n's own settings object a caller can reasonably set programmatically,
including `custom_telemetry_tags` and `redact_caller_executions` (n8n's default is `true`); the top-level
`nodeGroups` are not written. A node writes the attributes n8n's create and update schemas accept (`notes`,
`on_error`, `retry_on_fail`, `max_tries`, the telemetry tags, `extends_credential` with at most 128 characters,
and the like), numbers exactly as given; a node's
`webhookId` is never taken from a caller. Everything a workflow read reports is accepted, so a read workflow
can be sent back unchanged, but some of it is not written: `binary_mode` and `credential_resolver_id`, which
n8n ignores on write, and the `created_at` and `updated_at` of a node. A save setting a read reports as
`DEFAULT` is accepted and left out of the request, because n8n's write schema takes only booleans and
`all`/`none`; n8n then applies its default. `error_workflow` is passed through as an opaque workflow ID and is
not checked against this connection's own allow-lists: n8n enforces its own access to that workflow when the
error trigger it names would actually run.

### What only `workflows.create` takes

All are optional, and one left out is not sent. `description` (at most 4096 characters), `parent_folder_id`
(n8n refuses a folder outside the target project, so a folder never changes the project the targets check;
omitted or `null` means the project root), `static_data` (an object, or a string holding JSON), and `pin_data`
(an object keyed by node name, or `null`). `static_data` and `pin_data` count towards the 4 MiB limit of the
whole definition, may hold confidential data, and no error quotes them; put no secret into them.

Of these, `workflows.update` takes only `parent_folder_id`, see
[Changes and their retry contract](#changes-and-their-retry-contract), and `workflows.get` reports neither
`static_data` nor `pin_data`.

### Withheld node parameters

No tool returns a node's webhook id or the path of a webhook, form trigger, or MCP trigger node: together they
form the URL that starts a workflow without authentication.

Qatlas replaces credentials in node parameters by fixed rules with `__qatlas_withheld__`. Code nodes and other
free text are not searched; credentials belong in n8n credentials, whose values no API returns.

`workflows.update` restores withheld values and the webhook id from the read that precedes its PUT; it refuses
a placeholder it cannot match to that read, and a change that would no longer withhold a restored value.
`workflows.create` refuses every placeholder.

`n8n.workflows.get`, `activate`, and `deactivate` are at version 2, `create` and `update` at version 3:
webhook paths and recognised credentials in `parameters` appear as `__qatlas_withheld__` and webhook ids are left out.

### `workflows.create` under a project, folder, or workflow restriction

`workflows.create` refuses outright, before any request, on a connection restricted by a **workflow**
allow-list without a folder target: a workflow that does not exist yet can never already be on that list. With
a folder target it is created inside that folder, see [Folders](README.md#folders). On a connection restricted
by a **project** allow-list, n8n's own `createWorkflow` schema does let a caller steer the target project
through `project_id` (`projectId` on the wire), so this provider requires it explicitly, checks it against
the allow-list locally, and forwards it; a connection without a project restriction may still name any
`project_id` its API key can reach, or leave it out, which n8n then places in the API key owner's personal
project. After the one changing `POST /workflows` request, this provider re-reads the new workflow and
re-applies the project allow-list to what n8n actually reports: if n8n did not honor `project_id` (an older
Public API version, for example), the result is reported as a **provider error**, not an invalid request,
because the request has already reached n8n and this milestone offers no delete tool to remove the
misplaced workflow; the caller is told to remove it directly in n8n. `workflows.update` cannot move a
workflow between projects at all (its own schema has no `projectId` field), so no equivalent risk exists
there; the same re-check still runs defensively after its one `PUT`. On a connection that excludes a project,
`project_id` is required and an excluded project is refused, see [Exclusions](README.md#exclusions).

## Pagination and cursors

Both list tools take `limit` (1 to 250, default 100, matching n8n's own default) and an opaque `cursor`, and
answer `has_more` and a `cursor` for the next page whenever n8n's own `nextCursor` was not empty. Each call
reads exactly one n8n page; Qatlas never follows `has_more` on its own. The cursor is n8n's own opaque value,
passed back unchanged.

`n8n.workflows.list` also accepts `active`, `name`, `tags`, and `project_id`, forwarded to n8n's own filters
of the same kind (`project_id` must be inside this connection's project allow-list when it has one).
`n8n.executions.list` accepts `workflow_id`, `status`, and `project_id` the same way; with a project
allow-list, `project_id` must be on it and `workflow_id` stays required. Its `started_after` and
`started_before` are RFC 3339 times sent to n8n in UTC; an inverted range is refused locally. A follow-up call
with a cursor must pass the same filter values. Every returned page is still defensively re-filtered against
this connection's own allow-lists and exclusions after n8n answers, whether or not a matching filter
argument was given. On a connection that excludes a project but has no project target, `n8n.executions.list`
does not require `workflow_id`; it places each row through its workflow instead, as it does with a folder
target or exclusion, see [Exclusions](README.md#exclusions) and [Folders](README.md#folders).

## Executions and their errors

`n8n.executions.get` reads the base execution (`includeData=false`): its status, mode, timestamps, and retry
references, never its run data. Only when that status is `error` or `crashed` does it send one further,
bounded request with `includeData=true`, solely to read `data.resultData.error` (the message and the node it
names) and nothing else from that answer; every node's actual input or output, and the workflow snapshot n8n
attaches to an execution (`workflowData`), are read only as far as necessary to reach that one field and are
never part of the result. That second request is capped at 16 MiB; an instance that answers larger than that
is refused rather than parsed partially, and the execution's base status and timestamps are still returned,
without an `error` field, since the base read already succeeded on its own. Execution data (`data` with its
`redactionInfo`, `customData`, `workflowData`) and n8n's `includeData`, `ignoreDataSizeLimit`, and
`redactExecutionData` options are not offered.

n8n marks an execution's `finished` as deprecated; it stays in the output unchanged for compatibility and gains
no new meaning. `deletedAt` is always empty according to n8n's spec and is not returned.

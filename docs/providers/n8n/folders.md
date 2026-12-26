---
description: >
  Describes the n8n folder tools: their profiles, the project binding, what deleting a folder does, the
  refusal to delete a folder that holds an excluded workflow, and the routes they call.
type: knowledge
edit: shared
created: 2026-12-26
updated: 2026-12-26
---

# n8n folders

Configuration, targets, error classes, and cross-group limits are in [README.md](README.md); the retry
contract of every change is in [workflows.md](workflows.md#changes-and-their-retry-contract). The license and
scopes are in [rights per tool group](setup.md#rights-per-tool-group).

## Profiles

| Profile | Tools |
| --- | --- |
| `folders-read` | `n8n.folders.list`, `n8n.folders.get` |
| `folders-manage` | `n8n.folders.list`, `n8n.folders.get`, `n8n.folders.create`, `n8n.folders.update` |

`n8n.folders.delete` is in no profile and offered only by a `tools` list.

## Binding

Every folder tool takes `project_id`, an identifier or `personal` for the personal project of the API key
owner.

- With a project allow-list, `project_id` must be on it. An excluded project is refused.
- `personal` cannot be compared with a project target or exclusion, so a connection with either refuses it.
- A connection with a **workflow** allow-list refuses every folder tool: a folder reaches workflows beyond that
  list.
- A workflow exclusion restricts only `delete`. Folder names, paths, and counts can reflect excluded
  workflows.

All refusals are invalid requests, made before a secret is read and before any request is sent.

## Tools

- `list` takes the filters `parent_folder_id` (`null` for the top level), `name`, `tags`, and
  `exclude_folder_id`, the sort, and `skip` with `limit`. Each folder carries its path, parent, tags, and the
  number of workflows and subfolders in it. A further page remains while `has_more` is true.
- `get` carries the number of workflows and folders below it at any depth.
- `create` takes `name` and optionally `parent_folder_id`.
- `update` takes `name`, `parent_folder_id` (`null` moves to the top level), or both.
- A folder moves only within its project.

Folder names, paths, and tag names are untrusted data and are shortened. An n8n version without the folder
endpoints answers `not-found`.

## Deleting a folder

With `transfer_to_folder_id` (a folder of the same project, or `null` for the top level), n8n moves the
workflows and subfolders there and then removes the folder. Without it, n8n moves all workflows below the
folder to the top level of the project and **archives** them, and deletes all subfolders.

On a connection that excludes workflows, `delete` is refused when the folder or a subfolder holds one of them,
with or without a transfer target. Qatlas reads each excluded workflow and, if one lies in a folder, all
folders of the project. It also refuses when this cannot be established: an instance that does not report a
workflow's folder, a folder list that is incomplete, inconsistent, or longer than 5000 folders. A workflow
that n8n no longer knows lies nowhere. The check and the deletion are separate requests, so a workflow moved
in between is not seen.

## Routes

`GET` and `POST /projects/{projectId}/folders`, and `GET`, `PATCH`, and `DELETE
/projects/{projectId}/folders/{folderId}`.

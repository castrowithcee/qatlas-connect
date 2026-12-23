---
description: >
  Describes the Twenty CRM tools that read and change views and their columns, sorts, filters, and groups.
type: knowledge
edit: shared
created: 2026-10-22
updated: 2026-12-23
---

# Twenty CRM: views

## Views

`views.list` and `views.get` (`read`) are workspace-wide. Personal and widget views stay invisible and `get`
answers them like an unknown view, so the local filtering of a page rules out a `total_count`. Filter and group
values are untrusted workspace data of their own data class.

Older Twenty versions such as v2.27.0 answer the list of views all at once, newer ones such as v2.50.1 page it.
On an older version `views.list` orders the views by identifier and pages them itself, so `next_cursor` and
`has_more` hold on both.

`createdByUserWorkspaceId` of a view names the instance-wide user account behind a member, which no tool
addresses, so it is not output. Deprecated fields (`openRecordIn` of the view, `isOverridden`) are not output
either.

`views.create`, `update`, `delete`, `view-fields.*`, `view-sorts.*`, `view-filters.*`, `view-groups.update`, and
`delete` are confirmed, need a `tools` entry; no profile ticks them (rights: [Views](setup.md#views)). Each first
reads its view and refuses what `get` would not read and standard and index views. `update` changes name, icon, and
the grouping field of a TABLE or KANBAN view (active SELECT only; Twenty recreates all groups, losing visibility
and order); `view-groups.update` changes visibility and position. New views are workspace-wide and empty; `delete`
is permanent. Column, sort, and filter `create` refuse a foreign, inactive, or system field, column and sort also
an unsortable or used one. Filters are simple (no group, relation, or sub field) and checked by field type per the
tool help; their `update` keeps the field.

`views.create` also takes `position`, `is_compact`, `should_hide_empty_groups`,
`should_display_groups_as_tabs` (Twenty v2.58 or newer), and `group_load_limit` (1 through 10000; Twenty v2.42 or
newer, and v2.74.0 accepts only 8, 25, 50, and 100). Only a KANBAN view takes `kanban_column_width` (150 through
400), `kanban_aggregate_operation`, and with it `kanban_aggregate_operation_field_id`; only a LIST view takes
`list_pinned_field_id` (Twenty v2.65 or newer). The named fields must be active, non-system fields of the object.
`view-fields.create` also takes `aggregate_operation`, `view_field_group_id` (a column group of the view), `label`
(Twenty v2.63 or newer), and `conditional_availability` (Twenty v2.71 or newer), a `ConditionalEvaluationNode` tree
whose variables and functions Twenty checks. An older Twenty creates the view or column without an argument it is
too old for; the result names it in `ignored`.

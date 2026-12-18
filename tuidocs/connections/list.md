---
title: Connections list
order: 1
keywords: [connections, list, empty, new, test, clone, rename, delete, filter, group, state]
screens: [connections/list, connections/empty]
---
# Connections list

This list shows every **connection**, the route an agent takes to a service. The rows are grouped by provider and show `NAME`, `STATE`, `SERVICE`, `EFFECTS`, `TOOLS` and `DESCRIPTION`. An **effect** is what a tool does to data, such as read or create. The bar above the rows sets the `Group`, the `State` and the `Sort` order and holds the search.

## Keys

- {enter} or {edit} opens the form of the marked connection. On a group row {enter} folds the group.
- {next} moves into the pane at the right, where the terminal is wide enough, see the page on the pane beside a list.
- {new} adds a connection. {clone} starts a copy of the marked one.
- {rename} opens the form on the name. {delete} asks first, see Delete under Dialogs and lists.
- {test} tests the marked connection, see the page on the test.
- {search} filters the list. {setup} starts the guided setup.

## When the list is empty

The list says that a connection needs a service and a credential. If one of them is missing, {new} refuses and tells you which. Add them in the Library, or press {setup}, which adds both on the way. Once both exist, {new} opens the form of a new connection. If you already have connections, it first asks whether to start empty or from one of them.

## The hint line

If the vault holds renames the configuration does not know, a hint line appears at the foot. {down} from the last row reaches it, and {enter} opens the list of them, see the page on found renames.

More on this: `qconnect help configuration`.

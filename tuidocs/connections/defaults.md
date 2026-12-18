---
title: Defaults
order: 4
keywords: [defaults, default connection, domain, provider, tool, without connection, empty]
screens: [settings/defaults, settings/defaults/list, settings/defaults/empty, settings/defaults/form]
---
# Defaults

A default says which **connection** a tool uses when nobody names one. A connection is the route an agent takes to a service. Defaults are optional. Without one, a tool runs through the only connection that offers it, and asks for a name when several do.

You find Defaults under Settings, as a tab of its own.

## The list

Each row pairs a `PROVIDER OR TOOL` with a `CONNECTION`.

- {enter} or {edit} opens the form of the marked default.
- {new} adds a default. {delete} asks first, see Delete under Dialogs and lists.
- {search} filters the list. {setup} starts the guided setup.

## When the list is empty

The list then says that there is no default yet. {new} opens the form once at least one connection exists. Before that, the list says to create a connection first, and {setup} does it.

## The form

- `domain`: what the default is for. Enter the ID of a provider, such as `nextcloud`, so the default covers all its tools. Or enter the ID of one tool, such as `nextcloud.files.files.list`, for just that tool.
- `connection`: the connection that is used. Choose from the connections you have.

If a provider default and a tool default both fit, the tool default wins. A default that names a connection which cannot do the job is refused, never skipped. Example: if the default for `nextcloud` is a read-only connection, a tool that creates files is refused through it, and no other connection takes over.

{save} saves. {back} leaves, and asks first if you typed something.

More on this: `qconnect help configuration`.

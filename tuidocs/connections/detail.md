---
title: The pane beside a list
order: 2
keywords: [details, pane, overview, raw, copy, marked entry, side pane]
screens: [connections/detail, library/services/detail, library/credentials/detail]
---
# The pane beside a list

Where the terminal is wide enough, the lists of connections, services and credentials have a pane at the right that describes the marked entry. {next} moves into it. It never changes anything.

## Three tabs

{left} and {right} choose a tab.

- `Overview`: the most important facts. For a connection these are its service with the address, its credential, its state, what an agent may do through it, its targets and the description. For a service or a credential the pane also counts the connections that use it.
- `Details`: longer lists, such as the targets and tools of a connection, or the names of the connections that use a service or a credential.
- `Raw`: the entry as it stands in your configuration file. It never holds a secret value.

An **effect** is what a tool does to data, such as read or create. On a connection, `Tools` says `all` when the connection offers every tool its effects allow. `Temporary` names the tools it offers only until a set time, each with what is left and its end. Once that has passed the tool is gone from here, while `Raw` may still show it, since the file keeps it until a later save.

## Keys in the pane

- {up} and {down} still move through the list, so the pane follows the marked entry.
- {enter} opens the form of the marked entry.
- {copy} copies the text of the tab, and {info} explains the marked entry.
- {back} or {prev} returns to the rows. {next} goes on to the bar above the list, with group, state, sort order and search.
- {pageup} and {pagedown} scroll a text that is longer than the pane.

More on this: `qconnect help configuration`.

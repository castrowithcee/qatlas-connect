---
title: Add a target
order: 6
keywords: [add target, menu, builder, step by step, provider list, picker, exclusion, tick, level, search]
screens: [targets/add, targets/pick]
---
# Add a target

{new} in the list of targets opens a menu when there is something to offer. If the provider has nothing to offer, it opens an empty text line instead.

## The menu

A **target** is one part of a service, such as one folder. Typing filters the menu. {enter} chooses the marked row, or, with nothing matching, takes what you typed as a target. The rows are:

- A target that another connection to the same service uses, with the names of those connections.
- `new ...`, `step by step`: builds a target one part at a time. Each step offers the values the service already uses, and `*` stands for all. {back} steps back.
- `choose ... from the provider's list`: opens the picker below.
- `Add as exclusion`: the entries you choose next stay out of what the targets reach. The row then offers to switch back.
- `type a target`: the empty text line. If you type a web address of the service, a row offers to look up what it points to.

{save} takes what is typed and saves the form. {back} cancels the entry.

## The picker

The picker reads what the service has, with the credential of the connection, and shows one level at a time as a table with `NAME`, `KIND`, `ID` and `PATH`. The title tells the level and how many entries you marked.

- {up} and {down} move. More entries load when you reach the last one. {reload} reads again.
- {space} ticks an entry. A provider that takes one target only has no ticks.
- {right} opens the marked entry to the level below, and {left} goes back up.
- {search} searches. Where the provider searches itself, it is asked after a short pause.
- {nextkind} shows the next kind of entry at this level.
- {enter} takes the ticked entries, or the marked one if none is ticked. The provider checks all of them, and none is taken unless all are right.
- {back} first clears a search, then goes a level up, and last closes the picker. With ticks it asks first.

More on this: `qconnect help configuration`.

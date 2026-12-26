---
title: Tools for a limited time
order: 9
keywords: [limited time, temporary, duration, offer, extend, end, until, tool]
screens: [choose/temporary, choose/duration, dialog:LimitCustomTitle]
---
# Tools for a limited time

A connection can offer a single **tool**, one action of a service, until a time you choose. If your agent has to delete one page today, you offer the delete tool for ten minutes. After that it is refused again by itself, and every other tool stays as it is.

## The list

It opens with {enter} on the row `temporary` of the form of a connection. Typing narrows it. The column `TEMPORARY` says for each tool:

- nothing: the connection does not offer it.
- `13m left`: offered for that time. `by` and a name with a star, such as `wiki.pages.*`, means that this entry offers it together with others. Whatever you change then applies to all of them.
- `always offered`: it is part of the selection. To limit it, first take it out there.
- `⊘ blocked`: an agent may not ask you for it. You can still offer it for a limited time, and the block stays.
- `10m once saved` or `ends on saving`: your change, which is not saved yet.

## Choosing a duration

- {enter} on a tool opens the durations, also for one that is offered already. The new duration then replaces the old one.
- `custom duration` asks for your own, such as `45m`, `2h30m` or `3d` for three days.
- `end on saving` ends the offer early. `undo the change` takes back what you chose here.

## In a request

If you accept a request of an agent for a limited time, the same durations open. There the time runs from accepting, and nothing else has to be saved.

## Keeping and saving

- {save} keeps your changes in the row. {back} closes the list and asks first if you changed something.
- {save} in the form saves them. Only then does the time start to run. The save also approves the connection, unless it was waiting for an approval before.

If you tick a tool in `tools` while it has a limited time, it is offered for good and its limit ends on saving.

More on this: `qconnect help configuration`.

---
title: Tools, profile and blocking
order: 8
keywords: [tools, tool picker, profile, blocked, effects, tick, groups, listed only, access, apply profile]
screens: [choose/tools, dialog:AskProfile]
---
# Tools, profile and blocking

A **tool** is one action of a service, such as listing files. An **effect** is what a tool does to data: read, create, update, delete or execute. A connection offers an agent only the tools you allow.

## The tool picker

It opens with {enter} on the row `tools` or the row `blocked` of the form of a connection. The title says which. In `tools` you tick what the connection offers. In `blocked` you tick tools that an agent may not ask you for later either. It has no effect on tools the connection already offers.

- Typing narrows the list at once.
- Rows at the top tick a whole effect: `all`, `read`, `create` and so on, each with its count. A tool marked `(listed only)` is never ticked that way. Tick it by its own box.
- The tools stand in groups. {enter} folds or opens the marked group.
- {space} ticks or unticks the marked row. {info} explains it.
- {save} keeps the ticks in the row and closes the picker.
- {back} closes it without keeping. If you changed ticks, it asks first whether to keep, discard or go on.

Nothing is saved until you save the form itself. If the connection offers a tool for a limited time only, the column `TEMPORARY` says for how long. Ticking that tool offers it for good and ends its limit. The row `temporary` sets one, see the page on tools for a limited time.

## The row access

`by effect` offers every tool of the effects you tick, also tools that a later version adds, but never one marked `(listed only)`. `selected tools` offers exactly the ticked tools. None ticked offers none.

## Choosing a profile

A profile is a starting selection of tools. The row `profile` shows `custom` while the ticks match no profile. If you choose a profile when you changed ticks by hand or when the connection is saved already, the dialog `Apply profile` asks whether to replace the access and tool ticks. It lists exactly what the profile selects.

- {yes} replaces the ticks. You can still change every tick afterwards.
- {no}, {back} and {enter} keep your ticks.

A profile is only a preselection. The ticks are what is saved, and they do not narrow what the credential itself may do at the provider.

More on this: `qconnect help configuration`.

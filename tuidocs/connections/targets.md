---
title: Targets
order: 5
keywords: [targets, target list, exclusion, label, remove, edit, reachable, excluded]
screens: [targets, targets/edit, targets/labels, dialog:AskRemoveTarget]
---
# Targets

A **target** is one part of a service that a connection is limited to, such as one folder of your Nextcloud. Without a target the connection reaches whatever its credential reaches. The title names what a target is for this provider, and the line below says how many you may have.

## The list

The list shows each `TARGET` with its `LABEL`. A `STATE` column appears once an entry is excluded.

- {new} adds a target, see the page on adding a target. If the provider takes only one, {new} refuses once you have it.
- {enter} or {edit} edits the marked target as text. {enter} takes it, {back} cancels the entry.
- {rename} gives the marked target a label, a name for yourself. Leave it empty to remove the label. The guided setup has no labels.
- {space} switches the marked entry between reachable and excluded, where the provider has exclusions. An excluded entry takes its part, with everything below it, out of what the targets reach. It wins over every target.
- {delete} removes the marked target after asking.
- {up} and {down} move.

A target is checked by the provider when you take it. A refused or double target stays typed with the reason.

## Keeping the list

{save} keeps the list and saves the whole form. In the guided setup it goes to the next step instead. {back} closes an unchanged list. With changes, it asks first, so nothing is dropped silently.

## The question before removing

The question names the target and says that it leaves the list. {yes} removes it. {no}, {back} and {enter} keep it. Nothing is saved until you save the form.

More on this: `qconnect help configuration`.

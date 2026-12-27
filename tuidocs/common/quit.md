---
title: Quit
order: 4
keywords: [quit, exit, unsaved, close]
screens: [dialog:AskLeave/quit]
---
# Quit

You get this question when you quit while a form or another screen holds input that is not saved. It says that quitting would lose it.

- {discard} throws the input away and quits.
- {save} saves it first.
- {back} keeps editing, and {enter} gives the same answer.

Without unsaved input nothing is asked. {quit} quits at once from the tab line, a list and the Logs screen. Where you type text, {quit} is only a letter, so leave the field first. {forcequit} copies marked text. Without a mark it does nothing while you type, and quits only where no text is entered. It asks this question too when something unsaved would be lost.

A connection test that is still running is abandoned when you quit, and its result is dropped.

More on this: `qconnect help keys`.

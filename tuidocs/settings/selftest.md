---
title: Self-test of this device
order: 4
keywords: [self-test, selftest, measure, speed, storage, report, save as file, cancel]
screens: [settings/self-test, settings/self-test/run]
---
# Self-test of this device

The self-test measures how fast this program works on this device, mainly its disk: how quickly it reads while something is written, and how long it waits when several windows or agents save at the same time. You need it only when the program feels slow or somebody who helps you asks for it.

It works with made-up data in a folder of its own, which it removes afterwards. It neither reads nor changes your connections, secrets or the log.

## Starting it

{enter} on `storage` starts it at once, without a question. It takes some minutes and keeps the disk busy. Better wait while agents, the AI programs that work for you, do something urgent.

## While it runs

The screen shows how far it is.

- {back} cancels. The program waits until the folder is removed. There is then no result.
- {forcequit} ends the whole program, once the folder is removed.

## The result

A table with the measured times. There is no simple good or bad. It is meant for comparing: with another device, or with an earlier run.

- {up} and {down} scroll.
- {write} saves the result in the folder for temporary files and shows the name of the file. You can pass it on: it holds the version, the kind of system and the measured values, but nothing of your connections.
- {back} closes the result. If you did not save it, it is gone, and you can measure again.

More on this: `qconnect help selftest`.

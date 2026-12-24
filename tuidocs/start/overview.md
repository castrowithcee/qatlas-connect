---
title: Tiles, hints and the latest calls
order: 1
keywords: [overview, tiles, next steps, recent activity, heatmap, empty, none configured, update available]
---
# Tiles, hints and the latest calls

This page explains what the Overview shows. An **agent** is an AI program that works for you. You can only look and jump from here, nothing is changed. {down} goes to the first tile, {enter} opens the area that belongs to the marked one.

## The tiles

- `Connections`, `Services` and `Credentials` count your entries, `Tokens` the keys with which an agent may approve changes itself.
- `Requests` counts what agents have asked for and you have not decided.
- `Approvals` counts connections that get no secrets until you approve them.
- `needs encrypted vault`: this exists only once the vault, the protected store for your secrets, has a passphrase. If a vault of an earlier version has none, it hands out no secret until you set one.
- `vault locked` or `passphrase needed here`: the number cannot be read yet. {enter} on the tile opens the list, where you can enter the passphrase.

## Next steps

The program names what is missing or waiting: set up the vault, set up a first connection, test one, decide a request, approve a connection, set a passphrase, move an old `credentials.yaml` into the vault. {enter} opens the place. You may leave every step open.

## Recent activity

The latest calls with time, tool, connection and result. A **call** is a single action that an agent or you carried out through a connection. A tick means it worked, a cross that it did not. The whole log is in the area Activity.

Where there is room, a grid beside it shows one cell for each day. The darker, the more calls that day.

## Nothing there yet

On a fresh installation the tiles say 0, the vault is `none configured`, and no calls are logged. That is no error. The first next step, `set up the vault`, chooses the passphrase. {setup} leads you step by step to a first connection.

If there is a newer version of the program, the header shows `Update` with the running and the newer version. {update} asks about installing it.

More on this: `qconnect help start`.

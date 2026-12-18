---
title: Connections
order: 4
keywords: [connections, area, route, agent, service, credential, targets, tools, defaults]
screens: [connections]
---
# Connections

A **connection** is the route an agent takes. It joins one **service**, the program you reach, with one **credential**, how you log in there, and it sets what an **agent**, an AI program that works for you, may do on the way. You can give each connection its own limits. A read-only connection and a connection that may create things can lead to the same Nextcloud.

The Connections area holds the list of your connections. Its forms and pages are:

- The list and its pane, with the empty state.
- The form of a connection, with its targets, paths, tools and access.
- The result of a test.
- Renaming, and the renames the vault found.
- Defaults, which say which connection a tool uses when none is named.

## What an agent sees

An agent chooses a connection by its name. It sees the names, the descriptions and the permitted effects of your connections, never the address, the credential, the targets or a secret. Give each connection a short description, so an agent can tell them apart.

Start with {setup} if you have no connection yet. It leads through service, credential and connection in one go.

More on this: `qconnect help configuration`.

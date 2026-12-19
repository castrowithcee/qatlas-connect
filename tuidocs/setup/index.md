---
title: Guided setup
order: 2
keywords: [guided setup, steps, wizard, first connection, new connection, start]
---
# Guided setup

The guided setup takes you from nothing to a saved connection in six steps. A **connection** joins a **service**, the program you reach, such as a Nextcloud on your own NAS, with a **credential**, how you log in there. It also sets what an **agent**, an AI program that works for you, may do with it.

{setup} starts it from the tab line and from every list. If you already have connections, a first question offers an empty start or a copy of one of them.

## The six steps

1. Provider: the kind of service, such as Nextcloud.
2. Service: use one you have or add a new one.
3. Credential: use one you have or add a new one, with its secrets.
4. Scope: the name of the connection, its targets and a description.
5. Access: which tools an agent may use.
6. Summary: what will be saved, and the save itself.

## Moving through the steps

- {save} checks the step and opens the next one. A step the check refuses stays open with what you typed.
- {back} goes one step back and keeps what you typed. On the first step it cancels the setup and asks first, once you chose a provider.
- Nothing is written before the last step. Cancelling drops every step, also the secrets you typed.

After the save, {test} tests the new connection, and {back} opens the Connections list with it selected.

More on this: `qconnect help configuration`.

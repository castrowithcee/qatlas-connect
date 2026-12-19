---
title: Renaming
order: 10
keywords: [rename, dry run, name, service, credential, connection, id, references, approval, tokens]
screens: [rename, dialog:AskRename]
---
# Renaming

You can rename a service, a credential and a connection. Other entries refer to them by name, so a rename first shows what it touches, and nothing changes until you confirm.

## Starting a rename

- {rename} on a list opens the form of the marked entry with the cursor on `name`.
- In any form, type a new `name` and save with {save}.

If the form holds other changes, the rename comes first and they are saved under the new name afterwards. If your vault has a passphrase, the rename asks for it.

## The dry run

A question appears, such as `Rename connection wiki-main to wiki-family?`, with the note that nothing is changed until you confirm. Its lines say what a rename would do:

- `id`: the entry keeps its ID.
- `entry`: the old name becomes the new one.
- `rewrites`: places that name the entry and follow the new name, such as the connections that use a service.
- `approval` or `vault`: where an approval or a stored secret is bound to the name, and whether it is carried over. An approval is the release a connection gets before it may read from an encrypted vault.
- `warning`: for example an agent token, the key of an agent, that no longer reaches this entry after the rename.
- `outside`: places the program cannot change and leaves alone.

The lines scroll if they do not fit.

## Answering

- {yes} carries out the rename. Afterwards the status line says what moved, and which environment variables are now read under the new name. The program changes no environment variable.
- {no} or {back} cancels. Nothing is renamed.

If a rename stops half way, the Connections or Credentials list shows a hint line, see the page on found renames.

More on this: `qconnect help configuration`.

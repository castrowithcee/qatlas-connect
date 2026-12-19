---
title: Delete
order: 2
keywords: [delete, remove, question, confirm]
screens: [dialog:AskDelete]
---
# Delete

This question comes before an entry of a list, such as a service, a credential or a connection, is removed. It names the entry and says what happens to it.

- {yes} removes the entry.
- {no} or {back} keeps it.
- {enter} gives the answer that is marked, and that is always the one that keeps it.

The entry is removed from the configuration only. For a credential whose secrets are stored in the keyring or in the vault, the question says that the stored secrets stay where they are. Remove them first with {delete} on the secret's row in the credential, or later with `qconnect credential delete`.

A click outside the question does nothing, so a stray click never deletes.

More on this: `qconnect help keys`.

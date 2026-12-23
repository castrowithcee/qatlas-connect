---
title: Export, what goes along and with which secrets
order: 1
keywords: [export, select, tick, all, secrets, mode, encrypted, age, plain text, clipboard, not possible]
screens: [export/select, export/mode]
---
# Export, what goes along and with which secrets

**An export with secrets is always encrypted.** Without the export passphrase nobody can read them.

## What to take along

- {space} ticks the marked row, or all of them on `all`. A connection brings its service and its credentials by itself.
- `defaults that name an exported connection` and `provider notes` are extras you need only if you use them.
- {search} narrows the list. {save} or {enter} goes on. {back} leaves the export, and asks first once something is ticked.

## With or without secrets

**Secrets** are the passwords and keys of your services.

- `without secrets`: the safest way. On the other computer you enter each secret yourself.
- `with secrets, encrypted with an export passphrase`: you choose a password only for this file. Without it nobody can open the secrets, not even you.
- The two ways that begin with `copy to the clipboard`: nothing is written to a file. You paste the text into the import in another window, also over a remote connection. Other programs can read the clipboard, so secrets go this way encrypted too.

`(not possible)` stands behind ways with secrets when the vault, the protected store for them, has no passphrase or cannot be read. The line below says why. If it is only locked, the program asks for its passphrase once you choose such a way.

The export file with secrets is a normal **age** file. If you need a secret in plain text, decrypt the file with `age -d` and the export passphrase, using the age tool. The result holds every secret readable, so delete it as soon as you are done.

{save} or {enter} chooses the marked way, {back} returns to the list with your ticks.

More on this: `qconnect help configuration`.

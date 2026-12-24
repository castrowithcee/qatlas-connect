---
title: Import, preview and result
order: 6
keywords: [import, preview, create, replace, skip, secrets, keyring, result, withdrawn, open, warning]
screens: [import/preview, import/result]
---
# Import, preview and result

## The preview

It lists what the import would do. Nothing is written yet.

- `create`, `replace` and `skip` say for each entry whether it is new, takes the place of yours or is left out.
- `changes connections of this installation`: connections of yours that use a replaced service or credential and would then work differently.
- `brings local access from the file`: the connection may read or write folders on this computer, or pass on stored logins.
- `without`: a credential that has no secret here until you enter one.
- `secret` and `warning` say which secrets the file brings, where they go, and whether they stand readable in it. They go to the **system keyring**, the password store of your computer, or to the **vault**, the protected store of this program.
- `Secrets go to` names both places, the chosen one in brackets. {space} or a click changes it for this import only. A place that says `not available` cannot be chosen.

- {save} writes everything in one go. If something fails, nothing stays half done.
- {back} goes a step back. Nothing is changed.

Go back if you do not know a connection, or the local access it brings.

## The result

It says how many entries were created, replaced and skipped. Look for these lines:

- `next`: credentials whose secret you still have to enter, in the area Library.
- `withdrawn`: connections that lost their approval because their secret was replaced.
- `open`: connections that get no secret from the vault until you approve them, in the area Access.
- `warning`: what did not work, with the reason.

{enter}, {save} or {back} goes on to a question, if one follows, or closes the import.

More on this: `qconnect help configuration`.

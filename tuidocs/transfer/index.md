---
title: Export and import
order: 9
keywords: [transfer, export, import, backup, move, other computer, file, copy]
screens: [settings/transfer]
---
# Export and import

With these you take connections, services and credentials along to another computer, or keep a copy of them. An encrypted vault, the protected store for your secrets, asks for its passphrase first.

- `export`: {enter} asks step by step what goes along, whether the **secrets** do, the passwords and keys of your services, and where it is written. Nothing is written before you confirm the preview at the end.
- `import`: {enter} asks for such a file, shows what it would change here, and writes only after you confirm.

## What goes along

- The services, credentials and connections you choose, and everything a connection needs.
- On request the defaults, which name the connection used when none is given, and your notes on providers.
- Secrets only if you ask for them, and only with an encrypted vault. Otherwise you enter them again on the other computer.

Never part of it: which connections you have approved, the tokens with which agents approve changes themselves, the log and the settings of the vault. They stay with this computer.

## As a backup

An export without secrets brings your connections back, but not the passwords. For a full copy choose `with secrets, encrypted with an export passphrase`. You choose that password for the file yourself. Keep it somewhere else than the file.

Treat every export file with care, also one without secrets: it names your services, their addresses and folders.

{back} leaves this page. During an export or import it goes back one step.

More on this: `qconnect help configuration`.

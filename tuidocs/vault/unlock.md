---
title: Unlock and lock the vault
order: 2
keywords: [unlock, lock, passphrase, admin session, agents, wrong passphrase]
screens: [dialog:UnlockTitle, dialog:AskLock]
---
# Unlock and lock the vault

{lock} asks one of two questions, depending on whether the vault is locked or open.

## Unlock vault

Type the passphrase of the vault. Nothing of it is shown.

- {enter} unlocks the vault. From then on agents can use every connection you approved, without asking you, until the vault locks again. It also starts the **admin session**: for a while you can make changes in this window without entering the passphrase again.
- {back} cancels. The vault stays locked.

A wrong passphrase changes nothing, and you can type again. You can try as often as you like. If you forgot it, {next} sets a new one with your recovery key. Without that key, {next} leads to an empty vault: you enter your secrets again, and the old vault is kept.

Cancel when you only want to look around or change nothing that needs a secret. Most screens work with a locked vault too.

The vault locks by itself after the times in the vault settings, usually after 12 hours without use, and when the computer restarts. If `keep unlocked` is on, it stays open instead.

## Lock the vault now?

- {yes} locks the vault for this window, for every other window and for all agents. Calls that need a secret from it fail until someone enters the passphrase again. Even with `keep unlocked` on, it then stays locked, after a restart too.
- {no} or {back} leaves it unlocked.

Lock it when you do not want agents to work while you are away, or when something looks wrong. Nothing is lost by locking. Choose {no} when an agent is in the middle of a task that should finish.

More on this: `qconnect help vault`.

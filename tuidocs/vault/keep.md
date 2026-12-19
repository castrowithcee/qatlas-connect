---
title: Keep the vault unlocked
order: 6
keywords: [keep unlocked, machine key, restart, without passphrase, warning, server]
screens: [dialog:AskKeepUnlocked]
---
# Keep the vault unlocked

**After a yes, the key to the vault lies on this computer.** Every program that runs under your user account can open the vault with it. So can anyone who copies the whole disk, or takes a device whose disk is not encrypted.

The question comes when you save the vault settings with `keep unlocked` switched on.

- {yes} saves the setting and stores a **machine key**, a file that opens the vault in place of the passphrase. After a restart the first call opens the vault by itself. It no longer locks by time: the idle timeout and the max unlock time do not apply.
- {no} or {back} saves nothing, not even other rows you changed. {enter} does the same. The form stays as you left it.

## What stays

- Changes still need the passphrase: saving, approving, tokens and settings. The machine key is never enough for that.
- {lock} still locks the vault and deletes the machine key. It then stays locked until you enter the passphrase, after a restart too. Unlocking makes a new key.

Somebody who copied the machine key before you locked can open the vault with it until you unlock with the passphrase the next time. To shut out every copy at once, switch `keep unlocked` off and save.

## When to choose no

Say yes for a computer that has to work without you, such as a server at home, or one with an encrypted disk. Choose {no} on a laptop without disk encryption, on a computer others use under your account, and whenever entering the passphrase after a restart does not bother you.

More on this: `qconnect help vault settings`.

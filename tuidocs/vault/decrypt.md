---
title: Turn off encryption
order: 5
keywords: [turn off encryption, decrypt, unencrypted, readable, approvals, agent tokens]
screens: [dialog:AskDecrypt]
---
# Turn off encryption

**After a yes, every secret in the vault is stored in readable form.** Whoever can read the files of this computer or gets a copy of them, such as a backup, can then read your passwords and keys.

This question comes after you entered the current passphrase.

- {yes} turns encryption off. The passphrase is no longer needed for anything.
- {no} or {back} keeps the vault encrypted. {enter} does the same, because this answer is the marked one.

## What else goes away with a yes

- **Approvals:** every connection can read its secrets, changed ones too. An agent that edits the configuration file is no longer stopped.
- **Agent tokens:** all are deleted. A token lets an agent approve changes itself within limits.
- **The vault settings:** times and log retention go back to the usual values.
- **The question before a change:** the program no longer asks for a passphrase.

## Undoing it

You can encrypt again at any time with a new passphrase. The old tokens and settings do not come back, and copies made while the secrets were readable stay readable.

Choose {no} if you only want to be asked less often. For that, set a longer `admin timeout` or a longer `idle timeout` in the vault settings. If you do not want to unlock after each restart, `keep unlocked` is the smaller step: the files stay encrypted.

More on this: `qconnect help vault`.

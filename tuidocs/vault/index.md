---
title: Vault
order: 6
keywords: [vault, passphrase, recovery key, encrypt, lock, unlock, state, secrets, protection, vault process]
screens: [settings/vault]
---
# Vault

**Only the recovery key replaces a forgotten passphrase.** You see it once, as soon as the vault gets a passphrase. Without both nobody can open the vault. You then start over with an empty one and enter every password and key again. Keep both in a safe place outside this device.

The **vault** is a folder beside the configuration that holds your **secrets**, the passwords and keys of your services. A **passphrase**, a longer password, encrypts it: without the passphrase its files are unreadable.

## The state

- `no vault yet`: set it up with the first next step of the Overview. Else it is created when you store the first secret in it.
- `no passphrase`: the vault comes from an earlier version. It hands out and stores no secret until you set a passphrase. Every secret in it is kept, but until then anyone who gets at your files can read them.
- `encrypted, locked`: this window needs the passphrase. Look at the header: with `vault locked`, no connection can read a secret either. With `vault unlocked`, connections work, and only this window is still closed.
- `encrypted, unlocked`: connections you approved can use their secrets. A **vault process**, a program in the background, keeps the vault open for agents, the AI programs that work for you, even after you close this window.

{lock} unlocks or locks it from almost every screen. If the passphrase is missing, {lock} asks for a new one.

## The actions

{enter} on a row starts it. Which rows there are depends on the state.

- `encrypt`: sets the missing passphrase and keeps every secret.
- `change passphrase`: asks for the current one, then for a new one.
- `create recovery key`, `replace recovery key`, `remove recovery key`: manage the key for a forgotten passphrase. The row above shows whether there is one.
- `start over`: begins with an empty vault when the passphrase and the recovery key are both lost. It works with a locked vault too, asks first, and keeps the old vault.
- `migrate credentials.yaml`: moves secrets out of the readable file of an earlier version. The row appears only when there is such a file. No secret is read from that file, so the Overview names this step while the file holds entries.

The rows below are the settings, explained on the next page.

## What it does not protect against

An unlocked vault stops secrets from being read by accident. It does not stop a program that runs under your user account and is made to get at them.

More on this: `qconnect help vault`.

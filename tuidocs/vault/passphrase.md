---
title: Set or change the passphrase
order: 4
keywords: [passphrase, set, change, confirm, encrypt, new passphrase, current passphrase, forgotten, first secret]
screens: [dialog:VaultOfferTitle, dialog:VaultEncryptingTitle, dialog:VaultNewTitle, dialog:VaultConfirmTitle, dialog:VaultCurrentTitle]
---
# Set or change the passphrase

**A forgotten passphrase cannot be recovered.** You would have to get every secret in the vault anew. Write it down in a safe place before you go on. Several unrelated words are easier to remember than signs and harder to guess than one word.

## The first secret

`Set a passphrase for the vault?` comes when the first secret is about to go into the vault.

- A passphrase and {enter}, then the same once more: the vault is encrypted.
- {enter} on an empty line: the secret is stored in a file without encryption. Whoever can read your files can read it. You can encrypt later in Settings under Vault.
- {back}: nothing is stored.

## Encrypt later

`Set a passphrase for the vault` asks twice for a new passphrase and then encrypts everything in the vault. The connections that read from it now are approved at the same time, so look through them first. A connection with an extra certificate is approved only when the device is in your own network and matches that certificate. Otherwise it stays open, and the message says why and what to do next. {back} leaves the vault unencrypted. A copy made before, such as a backup, stays readable.

## Change it

- `Current vault passphrase` first checks the passphrase that applies now. The same question comes before encryption is turned off.
- `New vault passphrase` asks for the new one, and `Confirm the vault passphrase` for the same once more. If the two differ, nothing is changed and you start again with the first.
- {back} in any of these steps keeps the old passphrase.

After the change the vault is locked for agents until you unlock it with {lock}. Only with `keep unlocked` on does it open again by itself. An old copy of the vault folder still opens with the old passphrase. If somebody else knows it, also get new keys from your services.

More on this: `qconnect help vault`.

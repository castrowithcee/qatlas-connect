---
title: Set or change the passphrase
order: 4
keywords: [passphrase, set, change, confirm, encrypt, new passphrase, current passphrase, forgotten, first secret, no passphrase]
screens: [dialog:VaultOfferTitle, dialog:VaultEncryptingTitle, dialog:VaultNewTitle, dialog:VaultConfirmTitle, dialog:VaultCurrentTitle]
---
# Set or change the passphrase

**Only the recovery key replaces a forgotten passphrase.** Press {next} where the program asks for it. Without both you start over with an empty vault and enter every secret again. Write the passphrase down in a safe place before you go on. Several unrelated words are easier to remember than signs and harder to guess than one word.

## The first secret

`Set a passphrase for the vault?` comes when the first secret is about to go into the vault. There is no vault without a passphrase.

- A passphrase and {enter}, then the same once more: the vault is encrypted and the secret is stored. After that you see the recovery key once.
- {enter} on an empty line: the entry is refused and nothing is stored.
- {back}: nothing is stored.

## When an older vault has no passphrase

A vault of an earlier version may still have no passphrase. It then hands out and stores no secret, and calls that need one fail. That is why `Set a passphrase for the vault` comes as soon as the program starts, and whenever something is about to store or remove a secret in the vault.

- A new passphrase and {enter}, then the same once more: everything in the vault is encrypted and no secret is lost. Then you see the recovery key once, and after your answer what you had started goes on.
- {back}: everything stays as it is. You can go on looking around and set the passphrase later.

The connections that read from the vault now are approved at the same time. A connection with an extra certificate is approved only when the device is in your own network and matches that certificate. Otherwise it stays open, and the message says why and what to do next. To look through them first, go back with {back} and open the area Connections. Agents can use the vault afterwards, once you run `qconnect vault unlock` in a terminal. Readable copies of the vault in `backups/` are deleted then, or the next time you unlock with the passphrase, and the message says how many. A copy made elsewhere, such as a backup, stays readable.

If an earlier encrypted vault lay beside the readable secrets, it is not lost. The message afterwards names the folder that keeps it. Its earlier passphrase still opens it.

## Change it

- `Current vault passphrase` first checks the passphrase that applies now.
- `New vault passphrase` asks for the new one, and `Confirm the vault passphrase` for the same once more. If the two differ, nothing is changed and you start again with the first.
- {next} at the current passphrase sets a new one with the recovery key, if you forgot it. Without that key it leads to an empty vault.
- {back} in any of these steps keeps the old passphrase.

The recovery key stays valid after the change. The vault is then locked for agents until you unlock it with {lock}. Only with `keep unlocked` on does it open again by itself. Old copies in `backups/` are deleted after the next successful rename or migration. An old copy of the vault folder elsewhere still opens with the old passphrase. If somebody else knows it, also get new keys from your services.

More on this: `qconnect help vault`.

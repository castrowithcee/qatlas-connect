---
title: Start over with an empty vault
order: 11
keywords: [start over, empty vault, passphrase lost, recovery key lost, both lost, old vault, folder, interrupted]
screens: [dialog:StartOverTitle]
---
# Start over with an empty vault

**This is for a passphrase and a recovery key that are both lost.** If you still have the recovery key, use it instead: it sets a new passphrase, and you lose nothing. {next} in the question takes you there when the vault has such a key.

You get here with {next} from every question for the passphrase of the vault, or with the row `start over` in the area Settings under Vault. You need no passphrase for it.

## What you lose and what you keep

- **Lost:** every password and key in the vault, the approvals of your connections, the tokens of agents and the vault settings.
- **Kept:** your services and connections, and secrets in the keyring, the password store of your operating system.
- **Set aside:** the old vault moves to a folder of its own, still encrypted. If you find its passphrase again, it opens the folder. Nobody else can read it.

## The steps

1. {yes} goes on. {no}, {enter} and {back} cancel, and nothing changes.
2. Choose a new passphrase and enter it twice. {back} still cancels here.
3. A message names the folder of the old vault and the credentials that need their secret again. Note the folder down.
4. If there are readable copies of an earlier vault in `backups/`, that message names them first, and the next one asks once more. {enter} there deletes them. They may still hold secrets you lost. To keep something, leave the message open and copy the files elsewhere first.
5. You see the recovery key of the new vault once. Write it down and keep it outside this device.

**Every entry of the new passphrase deletes these copies**, also in another window or a terminal, and also after you ended the program at this message. So save what you need before you type the passphrase anywhere.

What you had started before the question does not go on. If you typed something in a form, it stays open, and you save it again. Only unsaved changes to the vault settings are dropped.

## Make it work again

1. Enter each missing secret in the area Library under Credentials. Or import an encrypted export, if you have one: in the area Settings under Transfer.
2. Approve each connection in the area Access under Approvals. Until then it does not work.
3. Create new tokens for your agents if they had any.

A password you no longer have must be issued anew by its service.

## If it was cut off

If the program ended in the middle, for example in a power cut, no passphrase opens the vault. Nothing is lost. The question `Finish starting over?` then comes by itself as soon as the program needs the passphrase, and also when you store the first secret of a new vault. {yes} finishes it, and such a secret is stored right after. The recovery key of the old vault does not help here.

If it did not work, the message says why, and the old vault is still there.

In a terminal, `qconnect vault start-over` does the same. An agent cannot do it.

More on this: `qconnect help vault`.

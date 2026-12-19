---
title: The export passphrase
order: 3
keywords: [export passphrase, confirm, encrypted, forgotten, wrong passphrase, import]
screens: [export/passphrase, import/passphrase, dialog:ExportPassTitle, dialog:ExportPassConfirmTitle]
---
# The export passphrase

**Without it, the secrets in the file cannot be read again, not by you either.** It is a password for this one file and has nothing to do with the passphrase of your vault, the protected store for your secrets.

## When you export

You choose it yourself, and nothing of it is shown while you type.

- `Export passphrase`: type a new one. {save} or {enter} goes on. An empty one is refused.
- `Confirm the export passphrase`: type the same again. If the two differ, you start over.
- {back} returns to the choice before. Nothing is written.

Several unrelated words are easy to remember and hard to guess. Do not use the passphrase of your vault: whoever gets the file and guesses it could then open the vault too.

Take the passphrase to the other computer on another way than the file. Both in the same message protect nothing.

## When you import

The program asks because the file is encrypted.

- Type the passphrase that was chosen at the export. {save} or {enter} goes on to the next step.
- {back} goes back. Nothing is imported.

If it is wrong, a message says so and nothing has changed. You can try again. If nobody knows it any more, make a new export on the old computer. If that one is gone too, you have to get the secrets anew from your services.

Cancel if you do not know where the file comes from.

More on this: `qconnect help configuration`.

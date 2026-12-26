---
title: Passphrase for a change
order: 3
keywords: [admin passphrase, admin session, save, unlock vault to continue, confirm change, wrong passphrase]
screens: [dialog:AdminTitleSave, dialog:AdminTitleUnlock]
---
# Passphrase for a change

With an encrypted vault, changing something needs its passphrase: saving an entry, storing a secret, approving a connection, showing a token. This keeps an agent, an AI program that works for you, from making such a change on its own by mistake. It does not stop a program that is made to operate this window while you are working in it. This question comes before the first change in this window.

- `Admin passphrase needed to save`: the vault is open, and only the proof is missing.
- `Unlock vault to continue`: the vault is locked in this window too. The passphrase opens it here and proves the change in one go. It does not open it for agents. {lock} does that.

## The answers

- {enter} checks the passphrase. If it is right, the action you started runs at once, and the **admin session** begins: further changes in this window run without this question until you press no key for a while, usually 10 minutes. Other windows ask for themselves.
- {back} cancels. Nothing is saved, and what you typed in the form is still there.

A wrong passphrase changes nothing. You can type it again. If you forgot it, {next} sets a new one with your recovery key, and this question then asks for the new one. Without that key, {next} leads to an empty vault. The change you started then does not go on.

With an `admin timeout` of 0 in the vault settings, the question comes before every change.

## When to cancel

The question follows something you did yourself: a save, an approval, a {enter} on a list. Cancel when you do not know what started it or are no longer sure about the change. You can repeat the action at any time.

Type the passphrase only here, in a window you opened yourself, never into a chat with an agent. Somebody who knows it can change and approve everything.

More on this: `qconnect help vault`.

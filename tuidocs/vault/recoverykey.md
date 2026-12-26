---
title: The recovery key
order: 5
keywords: [recovery key, forgotten passphrase, write down, keep, create, replace, remove, new passphrase]
screens: [dialog:RecoveryTitle, dialog:RecoveryMakeTitle, dialog:RecoveryReplaceTitle, dialog:RecoveryRemoveTitle]
---
# The recovery key

**You see a new key only once.** Write it down before you answer. The program stores it nowhere and never shows it again.

The **recovery key** is a long row of letters and digits that starts with `AGE-SECRET-KEY-`. It comes as soon as your vault has a passphrase. It is like a spare key that you leave with someone: you do not need it from day to day. If you forgot your passphrase, you set a new one with it, and everything in the vault is kept.

## Where to keep it

- **Outside this device**, for example on paper with your documents or in a password manager on your phone. If the device is lost, the key is lost with it otherwise.
- **Not beside a copy of the vault.** Whoever has the key and the files of the vault can read everything in it.
- Capital and small letters are the same. The hyphens belong to it.

## Your answers

- {yes}: you have written it down. After that you go on where you were.
- If you press {yes} just as the key appears, nothing happens yet. Wait a moment and press it again.
- No other key closes the view, and it never closes by itself. With {forcequit} the program asks first.

## Create, replace, remove

The area Settings shows under Vault whether there is a key. Each action asks for the current passphrase first, and {back} there changes nothing.

- `create recovery key`: makes the first one and shows it once.
- `replace recovery key`: makes a new one, for example when you lost the earlier one or somebody else saw it. The earlier one opens nothing any more.
- `remove recovery key`: takes it away. If you then forget your passphrase, you lose everything in the vault and start over with an empty one.

If a new key could not be made, the vault is fine all the same. {enter} goes on, and you can try again there. In a terminal, `qconnect vault recovery-key create` and `qconnect vault recovery-key remove` do the same.

Forgot the passphrase? Press {next} where the program asks for it. Lost this key too? Press {next} again there, and you start over with an empty vault.

More on this: `qconnect help vault`.

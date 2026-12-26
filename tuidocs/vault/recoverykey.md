---
title: Keep the recovery key
order: 5
keywords: [recovery key, forgotten passphrase, write down, keep, new passphrase]
screens: [dialog:RecoveryTitle]
---
# Keep the recovery key

**You see the key only this once.** Write it down before you answer. The program stores it nowhere and never shows it again.

The **recovery key** is a long row of letters and digits that starts with `AGE-SECRET-KEY-`. It comes as soon as your vault has a passphrase. It is like a spare key that you leave with someone: you do not need it from day to day. If you forgot your passphrase, you set a new one with it, and everything in the vault is kept.

## Where to keep it

- **Outside this device**, for example on paper with your documents or in a password manager on your phone. If the device is lost, the key is lost with it otherwise.
- **Not beside a copy of the vault.** Whoever has the key and the files of the vault can read everything in it.
- Capital and small letters are the same. The hyphens belong to it.

## Your answers

- {yes}: you have written it down. After that you go on where you were.
- If you press {yes} just as the key appears, nothing happens yet. Wait a moment and press it again.
- No other key closes the view, and it never closes by itself. With {forcequit} the program asks first.

## If something goes wrong

- If it says that there is no key yet, the vault is fine all the same. {enter} goes on. Make the key later in a terminal with `qconnect vault recovery-key create`.
- If you did not write it down or lost it, the same command makes a new one while you still know the passphrase. The earlier one then opens nothing any more.
- Forgot the passphrase? `qconnect vault passphrase --recovery-key` asks in a terminal for the key and then for a new passphrase.

More on this: `qconnect help vault`.

---
title: Forgotten passphrase
order: 10
keywords: [forgotten passphrase, forgot, recovery key, new passphrase, reset, wrong recovery key]
screens: [dialog:ResetTitle]
---
# Forgotten passphrase

**With your recovery key you set a new passphrase, and everything in the vault is kept.** You wrote the key down when the vault got its passphrase, or later in the vault settings. It starts with `AGE-SECRET-KEY-`.

You get here with {next} from every question for the passphrase of the vault. If the vault has no recovery key, {next} asks there whether to start over with an empty vault instead.

**You lost the key too?** Press {next} once more. You then start over with an empty vault, and the old one is kept.

## The steps

1. Type or paste the recovery key. Nothing of it is shown. Capital and small letters are the same, and blanks do not count.
2. Choose a new passphrase and enter it twice.
3. The message `The new passphrase is set` tells you that it worked. The old passphrase opens nothing any more.

After that the question you came from is open again. Enter the new passphrase there, and what you had started goes on. The recovery key only sets the passphrase. It does not unlock the vault and does not confirm a change.

{back} leads back to the question at any step. The passphrase then stays as it is.

## What else changes

- The recovery key stays valid. Keep it.
- If the vault was open for agents, the AI programs that work for you, it is locked before the change, even when the key turns out to be wrong. A message tells you at the end. {lock} unlocks it again.

## If it does not work

- `wrong recovery key`: nothing changed, and you can try again as often as you like. Compare the key with your note, letter by letter. If you made a newer key later, only that one works.
- `the vault has no recovery key any more`: it was removed meanwhile in another window or a terminal. Now only the passphrase opens the vault. Without it you start over with an empty one.

In a terminal, `qconnect vault passphrase --recovery-key` does the same.

More on this: `qconnect help vault`.

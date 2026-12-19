---
title: Choose a version, go back to an older one
order: 3
keywords: [versions, rollback, older version, prerelease, backup, restore, go back, newer]
screens: [choose/version, dialog:AskVersion, dialog:AskRestore]
---
# Choose a version, go back to an older one

**Going back has a price.** An older version lacks every repair made since, security ones too. If it needs an older copy of your configuration, changes to your connections since then are missing. Versions before `v0.30.0` cannot be reached from here at all.

## The list

- `running`: the version you use now. `newer` and `older` compare with it.
- `prerelease`: a preview for trying out, which may still have faults.
- {enter} asks about the marked version. {back} closes the list.

## Install this version?

- {yes} downloads and checks it. A newer one is installed like an update. For an older one the program first tries whether it can read your configuration, and it locks the **vault**, the protected store for your secrets, so that you enter the passphrase afterwards.
- {no} or {back} changes nothing.

Say no to an older version unless something is broken since the last update. Say no to a prerelease on a computer you rely on.

## Restore a backup?

Comes only when the older version cannot read your configuration. The question names the backup and its date.

- {yes} brings that backup back and installs the version. What you changed since that date is missing: new connections are gone, removed tools are offered again. The configuration of today is saved as a backup first.
- {no} or {back} changes nothing at all, and the version you have stays.

Choose {no} if you changed much since the date shown. Look through your connections after a yes.

## Back to the newer one

Choose it here again. If the older version does not have this list yet, `qconnect update` in the terminal gets the newest.

More on this: `qconnect help update`.

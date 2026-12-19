---
title: Update and restart
order: 2
keywords: [update, install, new version, release, restart, discard, vault, agents, checksum]
screens: [settings/update, dialog:AskUpdate, dialog:AskRestart]
---
# Update and restart

This page shows the running version of the program and whether a newer one exists.

- `version`: what is running now.
- `release`: the newer version, or why the program cannot update itself.
- `install update`: {enter} asks first, then installs. {update} does the same from the Overview and from every list of the other areas.
- `choose version`: a particular version, an older one too, see the next page.

## Update?

- {yes} downloads the new version, checks that it is genuine and complete, and puts it in place. If the check fails, nothing is changed. Your connections and secrets stay.
- {no} or {back} installs nothing. You can update at any time.

What happens to an open **vault**, the protected store for your secrets, depends on the `update behaviour` in its settings: either agents, the AI programs that work for you, simply go on, or it is locked and you enter the passphrase afterwards. On Windows it is always locked. The question says how many other running copies of this program it affects.

Say no while an agent is in the middle of something important, and update later.

## Restart?

The new version only works after a restart of this program. Usually it restarts itself. It asks when you have typed something that is not saved.

- {yes} restarts at once. **What you typed and did not save is lost.**
- {no} or {back} goes on in the old version. Save your input, leave the program with {quit} and start it again.

Choose {no} if you still need what you typed.

More on this: `qconnect help update`.

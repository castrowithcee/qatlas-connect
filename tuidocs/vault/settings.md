---
title: Vault settings
order: 1
keywords: [vault settings, idle timeout, max unlock time, admin timeout, log retention, update behaviour, keep unlocked, proxy, proxy exceptions, environment proxy, duration]
---
# Vault settings

These rows of the Vault page say how long the vault stays open and what happens on an update. They are stored in the vault itself, so you can change them only while it is encrypted and unlocked in this window. Otherwise they are read-only and say why. If the header says the vault is unlocked and they are still read-only, press {enter} on the row `window passphrase` to enter the passphrase for this window. The vault stays unlocked for your agents.

Write a duration as a number with a unit: `30m` is 30 minutes, `12h` is 12 hours.

- `update behaviour`: what an update of this program does with an unlocked vault. `handover` passes it on to the new version, so agents go on working. `lock` locks it, and you unlock it again afterwards. On Windows an update always locks.
- `idle timeout`: the vault locks when no secret was read for this long. Usual is `12h`.
- `max unlock time`: the vault locks this long after you unlocked it, used or not. `0s` turns this limit off.
- `admin timeout`: how long you can make changes in this window after entering the passphrase, counted from your last key press. Usual is `10m`. `0` asks for the passphrase on every change.
- `log retention`: how many days of the log of all calls are kept. Older days are deleted for good on the next call.
- `keep unlocked`: `on` opens the vault after a restart without the passphrase. The idle timeout and the max unlock time then do not apply. Saving asks first, with a warning.

macOS and Windows have three more rows. They count for every connection whose secret is in the encrypted vault, from the next call on. Such a connection does not use a proxy that the variables `HTTPS_PROXY` and `HTTP_PROXY` name. If your network needs a proxy, enter it here once.

- `proxy`: the address of your own proxy, such as `http://proxy.example:3128`. Empty means no proxy. Only connections over https use it.
- `proxy exceptions`: addresses that are reached without this proxy, separated by commas, such as `.intern.example,10.0.0.0/8`.
- `environment proxy`: `on` turns the protection off, and the proxy from the variables counts again. It cannot be combined with an address of your own.

Shorter times protect more but ask you more often.

## Keys

- {save} saves all rows. It may ask for the passphrase first.
- In a row with a time or a number you type the new value. On a row with fixed values, {enter} opens the list of them.
- {back} leaves, and asks first if you changed something.

An idle timeout, a max unlock time or a log retention you change reaches an open vault only after you lock and unlock it once. Turning `keep unlocked` off locks the vault at once.

If the rows say that `settings.age` is not understood, the file with the settings is damaged or comes from elsewhere. Until you save your own values, updates lock the vault, every change asks for the passphrase, no log is deleted, and on macOS and Windows no proxy is used.

More on this: `qconnect help vault settings`.

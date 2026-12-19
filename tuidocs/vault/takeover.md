---
title: Take over old settings
order: 9
keywords: [take over, old settings, config.yaml, earlier version, timeouts, backup]
screens: [dialog:AskTakeover]
---
# Take over old settings

Earlier versions kept some settings of the vault in the configuration file `config.yaml`: the idle timeout, the admin timeout and how many days of the log are kept. They now belong into the vault, where only the passphrase can change them. This question comes once, after you unlock the vault, when the file still holds such values. It lists them.

- {yes} takes the listed values into the vault. From then on they apply.
- {no} or {back} keeps the settings the vault has now. For a vault nobody has set up yet, those are the usual values. {enter} does the same.

Both answers remove the old values from `config.yaml`, so the question does not come again. A backup of the file is kept, and the message afterwards names it.

## When to say no

Programs other than this one can write `config.yaml`, an agent too. Say yes only if you recognise the values as your own. Look especially at:

- a very long `idle_timeout` or `admin_timeout`: the vault would stay open longer, or changes would run longer without the passphrase.
- a very small number for `retention_days`: the log of older calls would be deleted.

If you are not sure, choose {no}. Nothing is lost: you can enter each value yourself later, in Settings under Vault.

More on this: `qconnect help vault settings`.

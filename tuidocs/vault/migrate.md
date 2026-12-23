---
title: Move secrets from credentials.yaml
order: 8
keywords: [migrate, credentials.yaml, old file, earlier version, delete file, plain text]
screens: [dialog:AskMigrate, dialog:AskMigrateDelete, dialog:MigratePassphraseTitle]
---
# Move secrets from credentials.yaml

Earlier versions kept secrets in the file `credentials.yaml`, readable for everyone who can read your files. No secret is read from it any more: a credential whose secret is only there does not work until the secret is in the vault. This action moves the secrets into the vault in up to three questions.

## Vault passphrase

Comes only when the vault is locked. If it is open, the usual passphrase question for a change may come instead. The program has to look up what the vault already holds. {enter} checks the passphrase and goes on. {back} stops, and nothing has changed.

## Migrate credentials.yaml?

Lists what would move, as `credential.field`, never a value. It also names the credentials that will read from the vault instead of the system keyring, the password store of your computer.

- {yes} copies the secrets into the vault, checks that they arrived, and switches those credentials over.
- {no} or {back} writes nothing. {enter} does the same. Choose it if the list names a credential you do not know.

If the keyring could not be checked for a credential, a warning names it. A value that only the keyring holds is then not moved. Cancel, unlock the keyring and repeat the action if you want to be sure.

If there is no vault yet, the offer to set a passphrase follows. Without one the secrets are as readable as before.

## Delete credentials.yaml?

Comes after everything has moved, and says what did.

- {yes} deletes the old file. That cannot be undone, but its secrets are in the vault.
- {no} or {back} keeps it. The secrets then also stay in readable form on this computer.

Yes is usually right. Choose {no} only if you still want to look something up in the file, and delete it yourself afterwards. Backups of the file are not deleted.

More on this: `qconnect help vault migrate`.

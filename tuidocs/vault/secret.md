---
title: Store or remove a secret
order: 7
keywords: [secret, store, remove, masked, password, key, token, replace, credential]
screens: [dialog:SecretTitle, dialog:AskRemoveSecret]
---
# Store or remove a secret

A **secret** is the password or key a credential logs in with. Both questions belong to a secret row in the form of a credential.

## Store a secret

Type or paste the value. The line shows only dots, and the program never shows a stored value again. The question names the credential and the place it goes to: the system keyring, which is the password store of your computer, or the vault.

- {enter} stores it at once, without a further {save}. A value stored there before is replaced and cannot be brought back. With an encrypted vault the passphrase may be asked first. If the vault has no passphrase yet, you set it first. Without one nothing is stored.
- {back} stores nothing. An earlier value stays.

An empty line is refused. Cancel when you are not sure that the value belongs to the row shown: a wrong one only shows when the service refuses the login. Test a connection that uses it afterwards.

## Remove a secret

- {yes} deletes the stored value. It cannot be brought back. Connections with this credential can then no longer log in, until you store a new one.
- {no}, {back} or {enter} keeps it.

An environment variable, a value set outside this program, is never deleted.

Removing it here does not make a key invalid at the service in general. If somebody else may know it, also delete it at the service.

Choose {no} if you only want to replace the value. Then press {enter} on the row and type the new one.

More on this: `qconnect help credential`.

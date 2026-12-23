---
title: Credentials
order: 2
keywords: [credentials, secrets, storage, keyring, vault, environment variables, role, empty, form]
screens: [library/credentials/list, library/credentials/empty, library/credentials/form]
---
# Credentials

A **credential** says how you log in to a service and where the secrets for it are kept. The configuration holds no secret itself. The values live in the system keyring, the password store of your computer, in the vault, a protected file next to the configuration, or in environment variables.

## The list

The list groups credentials by provider and shows `NAME`, `STORAGE` and `SECRETS`, where a tick marks each secret that is stored. The pane at the right shows the marked entry, with the count of connections that use it. {next} moves into the pane.

- {enter} or {edit} opens the form. {new} first asks whether you want a credential or a payload secret, see the page on payload secrets.
- {clone} copies where the secrets are stored, never a secret value.
- {rename} opens the form on the name. {delete} asks first, see Delete under Dialogs and lists.
- {setup} starts the guided setup.

When the list is empty, it says that there are no credentials yet. {new} starts here too with the question for a credential or a payload secret.

## The form

It has three sections: General, Credential and Advanced.

- General: `name`, `provider`, `id` (read-only, given at the first save).
- One row for each secret the provider asks for. The row says whether a value is stored, never what it is. With environment variables the row holds the name of the variable.
- {enter} on such a row asks for the value, masked. This works on a saved credential. A new one says to save it first. {delete} on the row removes the stored value.
- Advanced, `secrets`: where the values are kept: `vault`, `system keyring` or `environment variables`. A new credential starts on the default store, which is the `vault` until you change it under Settings, Defaults. The section is closed while the row stands on `vault`. A system keyring that cannot be used here is marked as not available and cannot be chosen. If it is the default store, the vault is chosen instead and the form says so. A credential that already uses it keeps it.

{save} saves the entry. {back} leaves and asks first if you typed something. If your vault has a passphrase, saving and storing a secret ask for it.

More on this: `qconnect help configuration`.

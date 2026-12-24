---
title: Services
order: 1
keywords: [services, list, base url, provider note, new service, empty, form]
screens: [library/services/list, library/services/empty, library/services/form]
---
# Services

A **service** is one instance of a system you reach, such as the Nextcloud on your NAS: a provider and the root address it answers at.

## The list

The list groups services by provider and shows `NAME` and `BASE URL`. The pane at the right shows the marked service, with the count of connections that use it. {next} moves into the pane.

- {enter} or {edit} opens the form. On a group row {enter} folds the group.
- {new} adds a service. {clone} starts a copy of the marked one.
- {rename} opens the form on the name. {delete} asks first, see Delete under Dialogs and lists.
- {search} filters the list. {setup} starts the guided setup.

## When the list is empty

The list then says that there are no services yet. {new} chooses a provider and adds its root address. {setup} also adds a service, together with a credential and a connection.

## The form

- `name`: a short name you choose, without spaces. Connections refer to the service by it.
- `provider`: the kind of system. In a new service, {enter} opens the table of providers.
- `id`: read-only. It is given at the first save and stays when you rename the entry.
- `base url`: the root address, with http or https and without /api, such as `https://nas.local`. A provider without one does not show the row.
- Some providers have server addresses instead of, or besides, `base url`, such as one to receive and one to send. Each has a row for the server name, `port` and, where there is a choice, `encryption`. Type the name and port as your provider states them, never a whole address with `://`. The port starts with the usual one for the encryption and follows it until you change it. An optional address may stay empty. Choosing another provider drops what you typed here.
- `provider note`: an optional line on what the provider stands for here, such as `family cloud`. Agents see it, so it must hold no secret and no personal data.
- `certificates`: extra certificates that count only for this address, for a device at home that made its own. {enter} opens the dialog, see the page on certificates of a service.

{save} saves. {back} leaves, and asks first if you typed something. A changed name first shows a dry run, see the page on renaming. If your vault has a passphrase, saving asks for it.

More on this: `qconnect help configuration`.

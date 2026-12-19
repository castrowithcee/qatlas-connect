---
title: Payload secrets
order: 3
keywords: [payload secret, forward, fields, login, passed on, masked, release]
screens: [library/credentials/payload]
---
# Payload secrets

A **payload secret** is a bundle of named values, such as the username and the password of an online shop. A tool can pass the values on to another website, for example to log in there. The agent names only the bundle, and nobody types the values again. The login of a connection itself is what a credential is for.

You reach this form with {new} on the Credentials list, by choosing `payload secret`.

## The form

- `name`: a short name you choose, without spaces.
- `id`: read-only, given at the first save.
- `secrets`: `system keyring` or `vault`, never environment variables. You cannot change it on a saved entry. To move the values, delete the payload secret and create it again.
- `description`: an optional line, such as `login of my online shop`. Agents see it, so never put a secret or personal data into it.
- One masked row for each field. The value is never shown and has at least 4 characters. On a saved field, an empty row keeps the stored value.
- `new field`: type a field name, such as `username`, and press {enter}. The row for its value appears above it.

{removefield} on a value row removes the field after asking. Its stored value is deleted when you save.

{save} stores the values and the entry together. {back} leaves, and asks first if you typed something.

## Passing it on

A payload secret is used only once a connection allows it. Tick it in the form of the connection, in the row `forward`. Without a tick its tools pass on none.

More on this: `qconnect help configuration`.

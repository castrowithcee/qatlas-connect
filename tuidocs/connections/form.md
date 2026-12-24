---
title: Form of a connection
order: 3
keywords: [connection form, sections, name, state, active for, service, credential, targets, tools, access, advanced, save]
screens: [connections/form]
---
# Form of a connection

This form edits one connection. A **connection** joins a **service**, the program you reach, with a **credential**, how you log in there, and sets what an **agent**, an AI program that works for you, may do. The list of sections at the left shows where you are.

## Moving and saving

- {next} goes to the next row, and {enter} does too on a text row. {pageup} and {pagedown} jump between sections.
- {save} saves the whole form. {back} leaves, and asks first if there are unsaved changes.
- {info} explains the row you are on. {keys} lists the actions of the form.

## The sections

- General: `provider` decides which services and credentials you can choose. `name` is the key agents use. `id` is read-only. `description` is an optional line that agents see, so it must hold no secret and no personal data. `state` is `active` or `disabled`, and a disabled connection serves and lists nothing. `active for` limits how long the connection stays active, either unlimited, for a fixed time from 10 minutes to 24 hours, or for a duration of your own, such as `7d` for seven days. Afterwards it refuses like a disabled one.
- Service and Credential: choose from the ones you have.
- Targets: `targets` and `paths`, see the pages on targets and paths.
- Tools: `profile` and `tools`, see the page on tools.
- Access: `access`, `effects` and `blocked`, see the page on tools, and `temporary`, see the page on tools for a limited time.
- Advanced: `uploads` and `downloads` name local directories whose files the tools may read or write, and `forward` lists the payload secrets its tools may pass on. It stays closed while it holds nothing.

## Saving a changed name

A new name does not save at once. First a dry run lists everything the rename touches, see the page on renaming. If your vault has a passphrase, saving asks for it.

More on this: `qconnect help configuration`.

---
title: Step 4, Scope
order: 4
keywords: [scope, name, targets, description, connection name, narrow]
screens: [setup/scope]
---
# Step 4, Scope

Here the connection gets its name and, if you want, a limit to a part of the service.

- `name`: a short name you choose, without spaces, such as `nas-files`. Agents pick the connection by this name. It is filled in with the short name of the provider, such as `nextcloud`, if no connection has that name yet.
- `targets`: a **target** is one part of a service, such as one folder. Without a target, the connection reaches whatever the credential reaches, and the row says `any`. {enter} opens the list of targets, where the hint of the provider names what a target looks like. For a Nextcloud, for instance, a folder is written like `folder/Documents`.
- `description`: an optional line about what an agent uses the connection for, such as `family photos, read only`. Agents see it, so never put a secret or personal data into it.

{save} checks the step and goes on to step 5. A name that is taken already is refused. {back} goes back to step 3.

A label, a name of your own for a target, can be given only later, when you edit the saved connection.

More on this: `qconnect help configuration`.

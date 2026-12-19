---
title: Step 1, Provider
order: 1
keywords: [provider, table, search, choose, kind of service, in force]
screens: [setup/provider, choose/provider]
---
# Step 1, Provider

A provider is the kind of service you want to reach, such as Nextcloud, BookStack or GitHub. This table lists all of them. It decides what the later steps offer: which secrets a login needs, what a target looks like and which tools exist.

- Typing narrows the table at once. It searches the names.
- {up} and {down} move. The column `IN FORCE` marks the one chosen now.
- {info} explains the marked provider.
- {enter} takes the marked provider. In the guided setup it opens step 2. In a form it fills the `provider` row, and the rows that depend on it follow.
- {back} leaves everything as it was. In the guided setup it cancels the setup and asks first once you chose a provider.

In the form of a credential the table also offers an empty choice, a credential without a provider. It then asks for every secret any provider knows.

If you come back to this step and pick another provider, steps 2 to 5 start again, because they offer what the provider defines. Nothing is saved at this step.

More on this: `qconnect help configuration`.

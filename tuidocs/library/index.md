---
title: Library
order: 3
keywords: [library, services, credentials, tabs, secrets, areas]
screens: [library, library/services, library/credentials]
---
# Library

The Library holds the building blocks of a connection, in two tabs: Services and Credentials. A **service** is the program you reach, such as a Nextcloud on your own NAS. A **credential** is how you log in there, and it says where the secrets are kept. A **connection** joins one of each. Several connections can share a service or a credential, so a secret is stored only once.

## Moving around

- {area} opens an area by the digit of its place on the tab line, the row of areas at the top. The digit of the Library opens it on Services.
- On the bar above the list, {left} and {right} switch between the tabs, and {down} goes into the list.
- {prev} brings you from a list back to the bar.

## What to do here

- Add, change, rename or delete a service or a credential on its tab.
- Check which connections use an entry: the pane beside the list shows that count.

You do not have to build the pieces by hand. {setup} adds a service and a credential on the way to a new connection.

Nothing is written until you save the form you made the change in. Secret values never go into the configuration file. They go to the keyring, the vault or the environment variable you chose.

More on this: `qconnect help configuration`.

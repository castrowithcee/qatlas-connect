---
title: Step 3, Credential
order: 3
keywords: [credential, secrets, password, token, keyring, vault, environment variables, new credential]
screens: [setup/credential]
---
# Step 3, Credential

A **credential** says how you log in to a service and where its secrets are kept. The configuration holds no secret itself.

- `credential` lists the credentials you have for this provider, and `(new credential)` at the end. With one you have, it is reused unchanged and keeps its secrets where they are.
- With `(new credential)`, more rows appear:
  - `name`: a short name you choose, without spaces.
  - One row for each secret the provider asks for, such as `token-id`.
  - Under Advanced, `secrets`: where the values are kept. `vault` is a protected file next to the configuration, locked with a passphrase. `system keyring` is the password store of your computer. `environment variables` suit servers and containers. It starts on the default store, which is the `vault` until you change it, and the section stays closed while the row stands on `vault`. A system keyring that cannot be used here is marked as not available and cannot be chosen. If it is the default store, the vault is chosen and the step says so.

Typed secrets are masked and never shown. They are stored only when you save in step 6. With `environment variables` the rows take the name of a variable that holds the secret, never the secret itself.

A required row must not stay empty. The step then says to type the secret or to choose `environment variables`. A row whose hint says it is optional may stay empty.

{save} checks the step and goes on to step 4. {back} goes to step 2 and keeps what you typed. Cancelling the setup drops the typed secrets.

More on this: `qconnect help configuration`.

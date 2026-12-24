---
title: Step 6, Summary
order: 6
keywords: [summary, save, test, connection test, saved, check]
screens: [setup/summary]
---
# Step 6, Summary

This step shows what the setup will write. Nothing is written before you save here.

- Each line names one decision: the provider, the service, the credential, the connection, its targets, any exclusions (parts that must stay out of reach), its description and its access. A service or credential is marked `new` or `existing, unchanged`.
- A service with server addresses lists each with its name, server, port and encryption.
- For secrets, the summary names where each one goes. It never shows a value.
- Where the screen has room, a link points to the setup guide of the provider, which tells you which rights its token needs.

## Keys

- {save} stores the new secrets first and then the configuration. If your vault has a passphrase, you may be asked for it first. If the save fails, everything you typed stays, and you can save again or go back.
- {back} returns to step 5. On a wide terminal, a step list at the left shows where you are.

## After the save

The screen then says that the connection is saved.

- {test} tests the connection. It makes a small safe request to the service with the credential. The result opens as a message.
- {back} opens the Connections list with the new connection marked. While a test runs, {back} cancels it.

More on this: `qconnect help configuration`.

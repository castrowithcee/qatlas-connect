---
title: Connection test
order: 9
keywords: [test, connection test, result, ok, failed, check, credential, setup guide]
screens: [dialog:ConnTestTitle]
---
# Connection test

A test checks whether a **connection** works: whether the service answers and accepts the **credential**, the login you set up. It sends a small safe request to the service with that credential. Nothing in your configuration changes.

## Starting it

- On the Connections list, {test} tests the marked connection.
- After the guided setup has saved a connection, {test} tests the new one.

While it runs, {back} cancels it and nothing is reported. A test that cannot run says why, for example when a secret is missing or the vault is locked. The message names what to open and do next.

## The result

The result opens as a message under the name of the connection.

- `[ok]` says that the service accepted the connection.
- `[failed]` names a class of failure and explains it in plain words, for example that the server did not answer, that it rejected the credential or that the secure connection failed. Where the provider uses more than one server, the explanation may name each one that failed and why, always in English. For some failures, the message adds the link to the setup guide of the provider, which tells you what the token needs.

{enter} or {back} closes the message. Other keys act only once the message is closed.

## When a test fails

- The secure connection failed at the certificate of a device in your private network: the TUI asks "Is this your own device?" and a yes lets the test run again.
- The connection waits for approval and its service has a certificate: the test still looks at the certificate of the device and asks or says what is wrong with it. A yes does not approve a connection that was never approved, the message then names the second step, Access, then Approvals.
- Server did not answer or secure connection failed: check the `base url` of the service and your network.
- The service rejected the credential or refused: check the secrets of the credential and the rights of the token.
- A secret is missing: open Credentials, edit the credential and store it.

More on this: `qconnect help configuration`.

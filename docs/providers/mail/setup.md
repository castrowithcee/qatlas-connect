---
description: >
  Guides a user without special knowledge through connecting any mailbox over IMAP and SMTP: finding the server data,
  what an app password is, a user name that differs from the address, adding it to Qatlas, the rights per tool group,
  naming the trash, drafts, and Sent folders, checking the connection, and fixing errors by symptom.
type: knowledge
edit: shared
created: 2026-12-24
updated: 2026-12-24
---

# Set up Mail (other provider)

This page shows how to connect a mailbox of a provider that has no own provider in Qatlas. Fields, tools, and targets
are described in the [provider page](README.md).

**The mailbox decides what is possible at all.** The rights you set in Qatlas (the connection's `tools`, `effects`,
and `targets`) limit it further. A connection can never do more than the login behind it.

## What you need

- The **server data** of your provider. Search its help for "IMAP", "SMTP", "mail program", or "set up manually". Write
  down for receiving (IMAP) and for sending (SMTP): the host name, the port, and the encryption.
- The **user name** of the mail login. Often it is the mail address, but some providers use a customer number or another
  name. Take what the help of your provider says.
- The **password**. An **app password** is a separate password that you create for one program in the settings of your
  provider. It can be revoked on its own, and providers with two-step verification usually require one. Create one for
  Qatlas where it is offered; otherwise use the password of the mailbox. A leaked password reaches the whole mailbox,
  whatever the targets say.
- The **mail address** of the mailbox. Qatlas uses it as the sender.

| Encryption in the provider's words | Form | Usual port |
| --- | --- | --- |
| IMAP with SSL or TLS | `imaps` | 993 |
| IMAP with STARTTLS | `imap+starttls` | 143 |
| SMTP with SSL or TLS | `smtps` | 465 |
| SMTP with STARTTLS | `smtp+starttls` | 587 |

Unencrypted connections are not possible. Sign-in only through a browser (OAuth), as Google and Microsoft require for
their accounts, does not work with this provider.

## Add it to Qatlas

1. Run `qconnect tui`.
2. In the Connections area, press `g` and follow the steps: provider "Mail (other provider)", the service with the
   server to receive and the server to send (name, port, and encryption of each), a credential, the target
   `mailbox/ADDRESS` with your mail address, and the access.
3. When the setup asks for the credential, enter the user name as `username` and the password as `password`.
4. After saving, press `t` to [check the connection](#check-the-connection).

Without the guided setup, add the service, the credential, and the connection to the configuration as in
[Configuration](README.md#configuration), with your own server data. Then store the user name and the password. Each
is read from standard input, so it does not appear in the shell history:

```sh
printf %s "$MAIL_USER" | qconnect credential set office-mail username
printf %s "$MAIL_PASSWORD" | qconnect credential set office-mail password
```

`office-mail` is the name of the credential in your configuration. Run `qconnect config validate` to check the
configuration file. It contacts no server. A password in the vault needs your approval of the connection: run
`qconnect vault approve`. Changing a server address needs a new approval.

## Rights per tool group

The password carries no scopes: it acts with every right of the mailbox.

| Tools | What the login needs |
| --- | --- |
| Read folders, messages, attachments | IMAP login, read access to the folder |
| Flag, move, move to trash, remove for good | IMAP login, permission to change messages in the folder; the server must offer `MOVE` (move, trash) or `UIDPLUS` (remove) |
| Copy a message | IMAP login, read access to the folder, permission to add to the destination |
| Create, rename, delete folders | IMAP login, permission to create, rename, or delete folders |
| Create, replace, remove drafts | IMAP login, permission to add to and change the drafts folder; `UIDPLUS` to replace or remove |
| Send a message or a draft | SMTP login with the same user name and password, plus the drafts and Sent folders above |

Sending, removing for good, and deleting a folder are offered only when the connection's `tools` list names them.

## Name the folders

The server usually marks its trash, drafts, and Sent folders, and Qatlas finds them. If a tool says that it cannot, add
the folder to the targets by its exact name, as `folders.list` shows it: `trash/PATH`, `drafts/PATH`, or `sent/PATH`,
for example `sent/Sent Items`. If the connection lists folder targets, the named folder must be among them or below one.
A name does not widen what the connection reaches.

## Check the connection

In `qconnect tui`, open Connections, select the connection, and press `t`. `[ok]` means that both servers accepted the
user name and password; no mail was sent. A failing test names each server that failed, "Server to receive" or
"Server to send", with the reason. A passing test does not show that the folders or the rights on them are fine.

## Fixing errors

A failing connection test says which server it is. Check that server's data:

| The test says | What to do |
| --- | --- |
| "cannot be reached" | Compare host, port, and encryption with the help of your provider. A firewall can block the port. |
| "certificate is not accepted" | Use the host name of the provider, not an alias. For your own certificate authority add `ca_certificates`. For your own device, confirm the question in `qconnect tui`. |
| "does not offer the chosen encryption" | Choose the other encryption and its port. |
| "does not accept the login" | Check the user name your provider names for mail programs, and whether an app password is needed. |
| "refused the connection" | Check in the settings of your provider that IMAP and SMTP are switched on. |

Every failed call has a **code** and a **message** from Qatlas. A second part with the server's own answer can follow;
it is marked untrusted, and the password never appears.

| You see | Cause | What to do |
| --- | --- | --- |
| `auth`: mail server rejected the user name or password | Wrong user name or password, or an app password is needed | Check the user name your provider names for mail programs. Create a new app password and store it again. |
| `auth`: the user name is unusable | Empty, longer than 256 bytes, or holds a line break | Store it again with `printf %s`. |
| `auth`: the mailbox password is unusable | Empty, longer than 1024 characters, or holds a line break | Store it again with `printf %s`. |
| `unreachable` or `timeout` | Wrong host or port, the form does not fit the port, or a firewall blocks it | Compare host, port, and form with the help of your provider. |
| `tls` | The certificate does not fit the host name, is not trusted, or the port expects STARTTLS | Use the host name of the provider, not an alias. For a STARTTLS port use a `+starttls` form. For your own certificate authority add `ca_certificates`. |
| `provider-error`: did not offer STARTTLS | The server offers no switch to TLS on this port | Use the port with TLS from the start (`imaps` or `smtps`). |
| `provider-error`: the service of this connection needs a server to receive and a server to send | An address is missing or has a wrong form | Fix the `addresses` of the service. |
| "does not offer MOVE" or "UIDPLUS" | The server lacks the capability | Use a tool that does not need it. |
| "names no ... folder" or "is marked as the ... folder" | The server marks no such folder | [Name the folder](#name-the-folders). |
| "does not exist, cannot be selected, or is outside its targets" | The named folder is wrong or not allowed | Check the name with `folders.list` and the folder targets. |
| `provider-error`: refused a recipient address (or the sender address, or the message) | The server declined a step; nothing was sent | Read the server's answer. Many servers send only from your own address. |
| "may have been sent" or "may have been applied" | The answer was unclear | Look into the mailbox and the Sent folder before repeating. |

---
description: >
  Describes the Mail (other provider) provider: one mailbox of any provider over IMAP and SMTP with a user name and a
  password or app password, the two server addresses and their encryption, the mailbox, folder, sender, and named
  folder targets, the tools and profiles, how reading, changing, drafts, and sending behave, what a server needs to
  offer, the connection check, and the error classes.
type: knowledge
edit: shared
created: 2026-12-24
updated: 2026-12-24
---

# Mail (other provider)

The provider `mail` connects one mailbox of any provider that offers IMAP and SMTP with a user name and a password or
app password. In German the editor shows the name "Mail (anderer Anbieter)". It lists and manages folders, lists and
reads messages and attachments, changes messages, keeps drafts, and sends mail. Every change needs confirmation.
Sign-in through a browser (OAuth) is not supported.

[Set up Mail (other provider)](setup.md) covers the values, rights, and errors.

## Configuration

The service has no `base_url`. It names two servers under `addresses`, both required:

| Address | Forms (default port) | Server |
| --- | --- | --- |
| `receive` | `imaps` (993), `imap+starttls` (143) | IMAP |
| `send` | `smtps` (465), `smtp+starttls` (587) | SMTP |

`imaps` and `smtps` use TLS from the start. The `+starttls` forms require the switch to TLS, and a server that does not
offer it is abandoned. The certificate and host name are always verified, and the user name and password leave only
afterwards. A server with its own certificate authority needs `ca_certificates` on the service. No server, port,
sender, or header comes from a tool argument.

The credential has the roles `username` and `password`. The user name is the login on both servers and need not be the
mailbox address; it is at most 256 bytes without control characters, and it is shown, not hidden like a secret.

```yaml
services:
  company-mail:
    provider: mail
    addresses:
      receive: imaps://imap.example.invalid:993
      send: smtp+starttls://smtp.example.invalid:587

credentials:
  office-mail:
    provider: mail
    type: keyring

connections:
  office-inbox:
    service: company-mail
    credential: office-mail
    targets: [mailbox/office@example.invalid, folder/INBOX, folder/Bin, trash/Bin]
```

## Scope

| Target | Binds |
| --- | --- |
| `mailbox/ADDRESS` | the mailbox address, used as the only sender; required, exactly one |
| `folder/PATH` | the folder and its subfolders; optional, repeatable |
| `folder/PATH/*` | only the subfolders; optional, repeatable |
| `sender/ADDRESS` | only messages from this address are listed and read; optional, repeatable |
| `trash/PATH`, `drafts/PATH`, `sent/PATH` | the folder of that task; optional, each at most once |

`exclude` takes folders (`folder/PATH`, `folder/PATH/*`) and senders (`sender/ADDRESS`) out again, and it always wins.
Folder names, subfolders, delimiters, and senders follow the same rules as for
[Infomaniak Mail](../infomaniak.mail/README.md#scope).

A named folder says only which folder has the task. It widens and limits nothing: it must lie inside the folder targets
and must not be excluded, and it cannot be excluded itself. It goes before the mark of the server. Before a change,
Qatlas asks the server whether the folder exists and can be selected; if not, nothing is changed.

The target picker lists the mailbox and its folders; `sender`, `trash`, `drafts`, and `sent` are typed.

## Tools

The tools are those of Infomaniak Mail under the prefix `mail.`: `folders.list`, `messages.list`, `messages.get`,
`attachments.get`, `messages.flag`, `messages.move`, `messages.delete`, `messages.expunge`, `drafts.create`,
`drafts.update`, `drafts.delete`, `messages.send`, and `drafts.send`. Only `mail` also has `folders.create`,
`folders.rename`, `folders.delete`, and `messages.copy`, and its `folders.list` names the number of messages of each
folder. Their arguments and limits are in the tool contract (`qconnect describe`).

The profile `read` is recommended and offers the four reads. `organise` adds flag, move, move to trash, copy, and
creating and renaming folders. `draft` adds creating and replacing drafts. `folders.delete`, `messages.expunge`,
`drafts.delete`, `messages.send`, and `drafts.send` are in no profile; a connection offers them only when its `tools`
list names them. Tools that read or write local files need a directory released under `files`.

## Behaviour

- Reading opens a folder read-only and never marks a message as read. Everything a mailbox answers is untrusted data
  from third parties.
- A change sends one request after it read the message, and it is never repeated. A message is named by folder, UID, and
  UIDVALIDITY from a listing.
- Deleting moves the message to the trash folder. `messages.expunge` removes one message for good.
- Creating and renaming keep every folder inside the targets, including parents the server creates and subfolders
  that move along. INBOX, the trash, drafts, and Sent folders, and every folder above them cannot be renamed or
  deleted. These are the folders the server marks with `SPECIAL-USE` and the named ones; a folder that a server does
  not mark and the connection does not name is not protected.
- `folders.delete` removes a folder without subfolders and all its messages for good, only when the given number of
  messages still matches. A message that arrives between that check and the deletion is deleted too. A connection with
  `sender` targets or exclusions deletes only an empty folder. Message counts include every sender.
- A draft is built from typed fields only, and `From` is the mailbox target. `drafts.send` sends only a draft in the
  structure these tools write, and leaves it in the drafts folder.
- Sending has one transfer. An unclear answer after it is reported as maybe sent. A copy goes to the Sent folder.

## What the server must offer

| Capability | Needed for | Without it |
| --- | --- | --- |
| `MOVE` | `messages.move`, `messages.delete` | the tool refuses and changes nothing |
| `UIDPLUS` | `messages.expunge`, `drafts.update`, `drafts.delete` | the tool refuses and changes nothing |
| `SPECIAL-USE` | finding the trash, drafts, and Sent folders | name the folder with `trash/`, `drafts/`, or `sent/` |

There is no fallback. Without a usable Sent folder, nothing is sent.

## Connection check

The check logs in on the receiving server and on the sending server and sends nothing. It asks both, also when the
first fails, and names each failed one, "Server to receive" or "Server to send", with the reason: it cannot be reached,
its certificate is not accepted, it does not offer the chosen encryption, it does not accept the login, or it refused
the connection. The result carries one error class: `unreachable`, `timeout`, `tls`, `auth`, or `provider-error`. It is
that of the first failed server, except that `tls` of either server wins, so that `qconnect tui` can ask about your own
device.

## Errors

The classes and the handling of the server's own answer are those of
[Infomaniak Mail](../infomaniak.mail/README.md#errors): Qatlas' message never carries server text or the password, and
the server's answer travels apart, marked untrusted.

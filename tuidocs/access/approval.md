---
title: Approve a connection
order: 2
keywords: [approve, approval, connection changed, source, origin, plus, minus, stays open, approve all, reject]
screens: [access/approvals/detail, dialog:AskApproveAll]
---
# Approve a connection

**After a yes, the connection gets its secrets, and agents can use it in full, as it is configured now.** Approve only what you changed yourself or have checked. The **vault** is the protected store that holds the secrets back until then.

## What to look at

- `status` says whether the connection is new or which parts changed.
- `source` says where the change came from. `changed outside qconnect` means that somebody edited the configuration file directly: you, another program or an agent. It is a hint, no proof.
- `origin` is the address the secret is sent to. If you do not know it, do not approve.
- `effects` are the kinds of action an agent may take, such as `read` or `delete`, `tools` the single actions. `targets` and `paths` limit what it reaches and from which folders.
- `files` are local folders it may use, `forward` are payload secrets, stored logins for other websites, that its tools may enter there.
- `certificates` names the address and who issued the extra certificate, or says that only those of the operating system count. Approve only certificates you know.

`+` marks what is added, `-` what falls away. `before -> after` shows a replaced value. `unchanged` stays as it was. {space} shows or folds the unchanged entries of a list.

## The answers

- {yes} approves the whole connection as it is now, not only the change. The passphrase may be asked first.
- {no} or {back} goes back. The connection stays in the list and cannot read its secrets.
- {logs} shows the calls and changes of this connection in the log. {copy} copies the text.

To reject a change, go back and correct or delete the connection in the area Connections. There is no other rejection.

## Approve all

{approve.all} on the list asks once for all open connections.

- {yes} approves each of them as it is configured now, including those you have not opened. It also removes old approvals that no longer belong to any connection.
- {no} or {back} approves none.

Cancel if you cannot explain even one entry of the list.

More on this: `qconnect help vault approve`.

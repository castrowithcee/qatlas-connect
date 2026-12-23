---
title: The list of approvals
order: 1
keywords: [approvals, requests, list, empty, kind, change, open, approve all]
screens: [access/approvals, access/approvals/list, access/approvals/empty]
---
# The list of approvals

Everything that waits for your decision, requests of agents first. Entries appear by themselves, you cannot add one.

## The column KIND

- `request`: an agent asks for tools that a connection does not offer. A **tool** is a single action, such as reading a page.
- `remove tools`: an agent asks to take tools away from a connection.
- `create connection`: an agent asks for a new connection.
- `approval`: a connection that is new or was changed. Until you approve it, the vault, the protected store for your secrets, gives it none, and calls through it fail. A connection that was there before and reads from the vault for the first time also appears here, even when you saved it yourself.

The column CHANGE says what it is about: how many tools and how long the request stays open, or which parts of the connection changed.

## Keys

- {enter} opens the entry. That decides nothing yet.
- {approve.all} approves all connections at once, after a question. The question names every new address that would get a secret, with its connections and, where the address changed, the one before. Requests are not part of it. Use it only when you know where every change came from.
- {search} narrows the list.

## When connections are missing

Approvals exist only with a vault that has a passphrase. The list says why it cannot show them:

- There is no vault yet, or it has no passphrase: it hands out no secret, so there is nothing to approve. You set a missing passphrase in Settings under Vault. The connections that read from the vault then are approved with it.
- The vault is locked, or not yet open in this window: {enter} asks for the passphrase. If a request is marked, {enter} opens that instead.

Requests show in every state of the vault. `No open approvals` means that there is nothing to do.

A line at the foot appears when a connection or credential was renamed outside this program and the vault still knows the old name. {down} from the last row reaches it, {enter} opens the list where you put that right.

More on this: `qconnect help vault approve`.

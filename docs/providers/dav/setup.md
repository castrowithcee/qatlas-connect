---
description: >
  Guides a user without special knowledge through connecting a CalDAV and CardDAV server by its address: what to
  look up at the provider, adding the address and the credential to Qatlas, choosing the access, checking the
  connection, the rights the account needs per tool group for reading and for changing, and fixing errors by symptom.
type: knowledge
edit: shared
created: 2026-12-18
updated: 2026-12-24
---

# Set up Calendar and contacts (other provider)

This page shows how to connect Qatlas to the calendars, tasks, and address books of a server that offers CalDAV or
CardDAV, which rights the account needs, and what to do when a request fails. Fields, tools, and targets are
described in the [provider page](README.md); this page names only the rights.

**The account on the server decides what is possible at all.** The rights you set in Qatlas (the connection's `tools`,
`effects`, and `targets`) limit it further. A connection can never do more than the account behind it.

## What you need

- The **address** your provider names for CalDAV or CardDAV, an `https` address such as
  `https://dav.example.invalid/remote`. Look for "CalDAV", "CardDAV", or "sync" in the help of your provider. If it
  names only a host, enter the host.
- The **user name** of the account, often an e-mail address.
- The **password**. Where the provider offers an app password, create one for Qatlas: it can be revoked on its own. Where
  only the account password exists, Qatlas needs that one.
- The IDs of the calendars and address books Qatlas may reach; the guided setup lists them for you.

Qatlas keeps the user name and the password in the system keyring or the vault, or reads them from environment variables.

## Add it to Qatlas

1. Run `qconnect tui`.
2. In the Connections area, press `g` and follow the steps: provider "Calendar and contacts (other provider)", the
   service with the address, a credential, the scope (calendars and address books), and the access.
3. When the setup asks for the credential, enter the user name as `username` and the password as `password`.
4. At the access step, `read` is recommended. `events`, `tasks`, or `contacts` also create and replace that kind of
   object and create and change its calendar or address book, each change after your confirmation. A delete is in no
   profile: only a `tools` list that names the delete tool offers it.

Without the guided setup, store both secrets on the command line. Each is read from standard input, so it does not
appear in the shell history:

```sh
printf %s "$DAV_USER" | qconnect credential set calendar-other username
printf %s "$DAV_PASSWORD" | qconnect credential set calendar-other password
```

`calendar-other` is the name of the credential in your configuration. Run `qconnect config validate` to check the
configuration file. It contacts no server.

**Calendars and contacts on different servers** need two services with their own addresses, and one connection each.
**Only calendars or only contacts:** bind only that kind. A kind the server does not offer says so when it is used.

## Check the connection

In `qconnect tui`, open Connections, select the connection, and press `t`. `[ok]` means that Qatlas found a calendar
home or address book home for every kind the targets bind, with the user name and password given. A call to a single
collection can still fail on the rights below.

## What does not work

- A provider whose calendar or contact service sits on another server than the one you enter, or that points to
  another server in its answers. Qatlas never sends the credential to a server you did not name; the test then says the
  server points to another server. Enter the address of the server that actually answers, if the provider names it.
- A server that accepts only Digest authentication or OAuth. Qatlas sends only Basic authentication.
- Google and Microsoft calendars and contacts, which need their own sign-in.

## Rights per tool group

The account carries the rights the server gives it per calendar and address book. Qatlas states only what it can tell
apart.

| Tools | Right the account needs |
| --- | --- |
| `calendars.list`, `address-books.list` | the account's own principal and home sets; no right on a single collection |
| `events.list`, `events.get`, `tasks.list`, `tasks.get` | read access to the calendar |
| `contacts.list`, `contacts.get` | read access to the address book |
| `events.create`, `.update`, `.delete`; `tasks.create`, `.update`, `.delete` | write access to the calendar |
| `contacts.create`, `.update`, `.delete` | write access to the address book |
| `calendars.create`, `.update`, `.delete` | right to create in, change, or delete from the calendar home |
| `address-books.create`, `.update`, `.delete` | the same right in the address book home |

- A tool works only on a collection that is also in the connection's targets. To create a calendar or address book,
  add its `calendar/ID` or `addressbook/ID` target first.
- The task tools need a calendar that accepts tasks. A calendar that reports its supported components without `VTODO`
  is refused with a message.
- A collection named in the targets that the account cannot see is absent from the lists.
- A calendar or address book the account may only read is refused on every change; ask its owner for write access, or
  keep the change tools off the connection.
- Changing an event with attendees can make the server send an invitation, a change, or a cancellation. Qatlas sends
  no mail itself.
- Every change reads the object first and sends one request that never replaces a newer version; see
  [Writing events, tasks, and contacts](README.md#writing-events-tasks-and-contacts).

## Fixing errors

Every failed call has a **code** and a **message** from Qatlas. For a refusal by the server, a second part with the
server's own answer follows; it is marked as untrusted and shortened, and the password never appears in a message.

### By symptom

| You see | Cause | What to do |
| --- | --- | --- |
| `auth`: the server rejected the user name or the password | The user name or the password is wrong, revoked, or an app password is needed | Check both at your provider. Store them again with the commands above. |
| `auth`: the user name is unusable | The stored user name is empty, longer than 256 bytes, or holds a colon or a control character | Store it again without a trailing line break. |
| `auth`: the password is unusable | The stored password is empty, longer than 1024 bytes, or holds a control character | Store it again without a trailing line break. |
| `no-service`: the server offers no calendar or contact service at this address | Nothing at the address or below `/.well-known/` answered as CalDAV or CardDAV | Check the address against the help of your provider; enter the address it names for CalDAV or CardDAV. |
| `no-service`: the server offers no calendars (or no address books) | The server answers, but not for this kind | Bind only the kind it offers, or add a second service for the server that offers the other. |
| `foreign-server`: the server points to another server | An answer or a redirect names another host or port, or not `https` | Qatlas does not contact it. Enter the address of the server that answers. If the provider requires that redirect, it does not work with this provider. |
| `provider-error`: too many redirects | Discovery followed 5 redirects without an answer | Check the address; enter the address the redirect finally leads to if it is on the same server. |
| `provider-error`: answered with a redirect, which is not followed | A call outside discovery met a redirect | Check the address and the path; a connection never follows it. |
| `permission`: this account may not read this collection | The account has no read access | Check the rights at your provider, or ask the owner of a shared collection. |
| `permission`: this account may not change this calendar (or address book) | The account has no write access there | Ask the owner for write access, or use another collection. |
| `provider-error`: the object no longer matches the etag (precondition failed), nothing was changed | Someone changed it after you read it | Read the object again and repeat the change on the new version. |
| `provider-error`: an object with this id already exists, nothing was written | The server already holds the id | Read the collection; the create tool generates a new id on each call. |
| `provider-error`: the id does not name an event, task, or contact | The id belongs to an object of another kind | Use the tool of the other kind, or check the id in the list. |
| `provider-error`: this object carries content that Qatlas Connect does not write | A replacement would lose recurrence, alarms, a photo, or the like | Change it in a calendar or contacts application. |
| `provider-error`: parent_uid must name exactly one task of this calendar | No task or several tasks of the calendar carry that UID | Read the tasks of the calendar and pass the UID of one. |
| Any error saying the change may have taken effect | A timeout, a 5xx answer, or a broken connection left the result open | Read the object before repeating the change; Qatlas never repeats it. |
| `permission`: this connection does not allow this calendar (or address book) | The ID is not in the connection's targets | Pass an ID the connection allows, or add the target. |
| `not-found`: this account does not hold this location | The ID is wrong, or the account cannot see it | Check the ID against `calendars.list` or `address-books.list`. |
| `provider-error`: this calendar does not support tasks | The calendar reports components without `VTODO` | Use a calendar that accepts tasks. |
| `rate-limited` | The server or a local limit asks to wait | Wait and retry. |
| `unreachable` | The server did not answer | Check the address and the network, then retry. |
| `timeout` | The server was slow | Retry. |
| `tls`: the TLS connection could not be established | The certificate of the server could not be verified from this machine | Check the system certificate store, the system clock, and any proxy on the network. Qatlas does not skip verification. |
| `invalid-provider-response` | The answer broke the shape, bounds, or path binding | Narrow the time range or the request; see [Limits](README.md#limits). |

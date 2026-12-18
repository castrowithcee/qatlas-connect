---
description: >
  Describes the Calendar and contacts (other provider) provider: CalDAV and CardDAV access to any server by its
  address with a user name and a password or app password, how the address is discovered and when a redirect
  is followed, what does not work, the calendar and address book allow-list, the read tools for calendars,
  address books, events, tasks, and contacts, the limits, and the error classes.
type: knowledge
edit: shared
created: 2026-12-18
updated: 2026-12-18
---

# Calendar and contacts (other provider)

The provider `dav` connects calendars, tasks, and contacts of any server that offers CalDAV or CardDAV, the way a phone
does under "Other". You give the address your provider names for the service, a user name, and a password or app
password. Qatlas finds the calendars and address books itself. It lists the calendars and address books a connection
allows and reads the events, tasks, and contacts in them. It changes nothing. In German the editor shows the name
"Kalender und Kontakte (anderer Anbieter)".

[Set up Calendar and contacts (other provider)](setup.md) covers the values, rights, and errors.

## Configuration

`base_url` is required: an `https` address, with or without a path, without user information, query, or fragment.
Enter what your provider names for CalDAV or CardDAV; a bare host works when the server answers there or below
`/.well-known/`. A path with `.` or `..` segments, a
backslash, or an encoded separator is refused before any secret is read or any request is sent; the message never
quotes the address.

The credential provides two roles. Only Basic authentication is sent.

| Role | Value |
| --- | --- |
| `username` | the user name, often an e-mail address; at most 256 bytes, no colon, no control character |
| `password` | the password or an app password; at most 1024 bytes, no control character |

```yaml
services:
  calendar-other:
    provider: dav
    base_url: https://dav.example.invalid/remote

credentials:
  calendar-other:
    provider: dav
    type: keyring
```

## Discovery and the address

For calendars and for address books separately, Qatlas asks for the `current-user-principal` at the address with its
path, then for the `calendar-home-set` or `addressbook-home-set` at that principal. If the principal or the home set of
that kind is missing, or the server answers 400, 403, 404, 405, 410, or 501 or something that is not a multi-status,
the same two steps run from `/.well-known/caldav` or `/.well-known/carddav`. A 401, a 429, any other 5xx, a transport
or certificate failure, and a location on another server end discovery at once.

If a home set names several addresses, all are checked for the host and the first is used. A user who needs a
different home set of the same server cannot choose it.

If a principal was found but no home set of the kind, the call says the server offers no calendars (or no address
books). If nothing was found, it says the server offers no calendar or contact service at the address. A connection
may bind only calendars or only address books; the other kind then says the server does not offer it. When calendars
and contacts live on different servers, add two services and two connections.

## One server only

A redirect is followed only during discovery, at most 5 times, for the status 301, 302, 303, 307, and 308, and the same
PROPFIND is sent again. Each target must be `https` on the same host and port; one that leaves them ends the call
before the next request. A redirect to a page without a DAV service, such as a login page, counts as nothing found there. Outside discovery no redirect is followed, also not for a change; the call reports that it refused one.

Every address in an answer, such as a principal, home set, collection, or event, must lie on that same host and port.
`https://host:443` and a host in capitals count as the same. An address on another server ends the call and says that
the provider points to another server; it does not name that server, and no request goes there, so the credential
never leaves the server of the address.

What does not work:

- A provider whose service sits on another server than the address you can enter, or that points to one in its
  answers. Use the address of the server that answers.
- A server that accepts only Digest authentication or OAuth. Only Basic authentication is sent.
- Google and Microsoft calendars and contacts, which need their own sign-in.

## Scope

| Target | Binds |
| --- | --- |
| `calendar/ID` | one calendar; repeatable, at most 100 |
| `addressbook/ID` | one address book; repeatable, at most 100 |

`ID` is the last path segment of the collection below its home set. It is one literal segment of at most 128 bytes: no
separator, no percent sign, no `.` or `..`, no control character. Matching is exact and case-sensitive. A connection
needs at least one target. Only listed collections are reported. Tasks need a `calendar/ID` target. A connection with
only calendar targets is not offered the contact tools, and one with only address book targets not the calendar, event,
and task tools.

```yaml
connections:
  calendar-main:
    service: calendar-other
    credential: calendar-other
    targets: [calendar/personal, addressbook/contacts]
    effects: [read]
```

## Choosing targets

The guided setup and the web page list the calendars and address books the account reaches, found by the same
discovery as the tools, and add the chosen ones as targets. It works on a draft connection without targets. Names are
untrusted data. There is no paging and no search.

## Tools

| Tool | Effect | Does |
| --- | --- | --- |
| `dav.calendars.list` | read | the allow-listed calendars |
| `dav.address-books.list` | read | the allow-listed address books |
| `dav.events.list` | read | the events of one calendar in a time range, filters optional |
| `dav.events.get` | read | one event |
| `dav.tasks.list` | read | the tasks (VTODO) of one calendar, by state and due range |
| `dav.tasks.get` | read | one task |
| `dav.contacts.list` | read | the contacts of one address book, filters optional |
| `dav.contacts.get` | read | one contact |

The profile `read` is recommended and offers all eight tools. Tasks take `state` (`open` or
`completed`), `due_from`, `due_to`, and `limit` (50 by default, at most 200). A calendar that reports no component
list accepts every component, so only a reported list without `VTODO` refuses the task tools.

An ID of an event, task, or contact may reach 255 bytes. An entry in a list whose ID cannot be addressed is left out of
the list; an entry that lies outside the collection ends the call as an invalid response.

## Limits

A multi-status answer is read up to 1 MiB, at most 500 nodes, nested at most 16 levels. A GET answer is read up to
64 KiB. A path has at most 16 segments of at most 255 bytes. Discovery sends up to four requests per kind, more
with redirects, before the actual request. Answers beyond a cap are refused instead of cut.

## Errors

| Class | Cause |
| --- | --- |
| `auth` | the user name or password was rejected or is unusable |
| `permission` | the account may not read the location |
| `not-found` | the account holds no such location |
| `unreachable`, `tls`, `timeout` | the server could not be reached, its certificate was not trusted, or it did not answer in 30 seconds |
| `rate-limited` | the server or a local limit asks to wait |
| `no-service` | the address serves no calendars or contacts, or not the kind asked for |
| `foreign-server` | the server points to another server or to an address that is not `https` on the same host |
| `invalid-provider-response` | the answer broke the shape, bounds, or path binding |
| `provider-error` | every other rejection, including a refused redirect and too many redirects |

The text of a server answer never reaches the message; it goes apart in the `provider` field of the error detail.
Remedies are in [Fixing errors](setup.md#fixing-errors).

## Untrusted data

Names, descriptions, and colors of collections come from the server and are untrusted data of the class
`dav-collections`. Events are of the class `dav-events`, tasks of `dav-tasks`, and contacts, which are personal data,
of `dav-contacts`. Qatlas bounds them and never renders, follows, or executes anything derived from them.

## Boundary

This provider lists calendars and address books and reads events, tasks, and contacts. It does not change an object or a
collection, does not follow a redirect outside discovery, and does not accept a free URL, method, or header from a tool
argument. The address is set by a person, never by an agent.

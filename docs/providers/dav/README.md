---
description: >
  Describes the Calendar and contacts (other provider) provider: CalDAV and CardDAV access to any server by its
  address with a user name and a password or app password, how the address is discovered and when a redirect
  is followed, what does not work, the calendar and address book allow-list, the tools for calendars, address
  books, events, tasks, and contacts with their effect and confirmation, the profiles, how calendars and address
  books are managed, how events, tasks, and contacts are written and what a replacement loses, the limits, and
  the error classes.
type: knowledge
edit: shared
created: 2026-12-18
updated: 2026-12-24
---

# Calendar and contacts (other provider)

The provider `dav` connects calendars, tasks, and contacts of any server that offers CalDAV or CardDAV, the way a phone
does under "Other". You give the address your provider names for the service, a user name, and a password or app
password. Qatlas finds the calendars and address books itself. It lists the calendars and address books a connection
allows, creates, changes, and deletes them, and does the same with the events, tasks, and contacts in them. Every
change needs confirmation. In German the editor shows the name "Kalender und Kontakte (anderer Anbieter)".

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
before the next request. A redirect to a page without a DAV service, such as a login page, counts as nothing found there.
Outside discovery no redirect is followed, also not for a change, so no write ever reaches another server; the call
reports that it refused one.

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
| `dav.events.create` | create | a new event; attendees may get an invitation |
| `dav.events.update` | update | replaces one event; attendees may get a change |
| `dav.events.delete` | delete | removes one event for good; attendees may get a cancellation |
| `dav.tasks.create` | create | a new task, optionally below a parent task |
| `dav.tasks.update` | update | replaces one task; this also completes it |
| `dav.tasks.delete` | delete | removes one task for good |
| `dav.contacts.create` | create | a new contact |
| `dav.contacts.update` | update | replaces one contact |
| `dav.contacts.delete` | delete | removes one contact for good |
| `dav.calendars.create`, `dav.address-books.create` | create | a new calendar or address book |
| `dav.calendars.update`, `dav.address-books.update` | update | its name, description, and (calendar) color |
| `dav.calendars.delete`, `dav.address-books.delete` | delete | removes it and everything in it for good |

Every change needs `confirm: true`; without it nothing is sent. A delete is offered only when the connection's `tools`
list names it, in no profile.

| Profile | Tools |
| --- | --- |
| `read` (recommended) | the eight read tools |
| `events` | the read tools, `events.create`, `.update`, `calendars.create`, `.update` |
| `tasks` | the read tools, `tasks.create`, `.update`, `calendars.create`, `.update` |
| `contacts` | the read tools, `contacts.create`, `.update`, `address-books.create`, `.update` |

Tasks take `state` (`open` or `completed`), `due_from`, `due_to`, and `limit` (50 by default, at most 200). A calendar
that reports no component list accepts every component, so only a reported list without `VTODO` refuses the task tools.

An ID of an event, task, or contact may reach 255 bytes. An entry in a list whose ID cannot be addressed is left out of
the list; an entry that lies outside the collection ends the call as an invalid response.

## Managing calendars and address books

These tools work only on an ID that a `calendar/ID` or `addressbook/ID` target names; no tool changes targets. To
create one, a person adds the target first, then the agent calls `create` with that ID. A new collection needs a
`name` (256 bytes) and takes a `description` (1024 bytes) and, for a calendar, a `color`. An existing collection
with the ID is never overwritten. `update` changes only what the call names; an empty `description` removes it, and
a partly refused change is reported.

`delete` removes the collection with **all** its entries. CalDAV and CardDAV report no number of entries. It takes
`name`, the current display name as the list tool reports it (empty if there is none), and the confirmation shows
it. A different name deletes nothing; the current one is returned in the `provider` field. The calendar the server
marks as default for invitations is not deleted, as far as its scheduling inbox in the calendar home names it.

Each call first lists the home set, proves that the ID is there (or, for `create`, is not) and of the right kind,
and then sends one request. Between the two another client can change the collection. A server may not offer these
functions; the call then says so.

## Writing events, tasks, and contacts

A change names its collection like the read tools, and every argument is checked before any secret is read or any
request is sent; no error quotes a value. Objects are described by structured fields. No iCalendar or vCard text,
header, method, or URL comes from an argument. The encoder escapes text, so a line break in a value stays text. The
object may be at most 64 KiB. An ID reaches 255 bytes.

- Event: `summary` (required, 256 bytes), `description` (4096), `location` (256), `start`, `end`, `all_day`, `timezone`,
  `rrule`, `status`, `organizer`, and `attendees` (at most 50).
- Task: `title` (required, 256 bytes), `description` (4096), `status`, `priority` (0 to 9), `due`, `percent`,
  `categories` (at most 20), and `parent_uid`.
- Contact: `name` (required, 256 bytes), `structured_name`, `emails`, `phones`, `addresses` (each at most 20),
  `organization`, `title`, `birthday`, `note`, and `urls`.

Event times are a date with `all_day`, a UTC time ending in `Z`, or a local time with an IANA `timezone`. A task `due`
is a date or an RFC 3339 time, stored in UTC. Recurrence of a task and alarms are not written.

**Create.** The tool generates the UID and the resource id (a random UUID with `.ics` or `.vcf`) and takes no `id`.
One PUT with `If-None-Match: *` stores the object, so no existing object is replaced. The result holds `id`, `uid`,
and the `etag` when the server reports one. A task with `parent_uid` is stored only if one query finds exactly one
task of the same calendar with that UID. Without it, one check refuses a calendar that does not support tasks.

**Replace.** `update` takes `id` and the `etag` as the read tools report it. Qatlas first reads the object with one
GET, refuses a changed etag, an object of another kind, and content it cannot keep, then sends one PUT with `If-Match`.
UID is kept, and `SEQUENCE` of an event or task is raised.

The required fields (`summary` and `start`, `title`, or `name`) are written. Every optional field the call omits stays
as stored, with its parameters; kept `attendees` keep their participation status. An empty value removes a field:
`""` for text, dates, `status`, and `rrule`, `[]` for lists, `{}` for `organizer` and `structured_name`, and `0` for
`priority` and `percent`. Named `attendees` are written anew with `PARTSTAT=NEEDS-ACTION`.

- Event: alarms and every other stored property are kept. An omitted `all_day` or `timezone` is taken from the stored
  start, an omitted `end` is kept, and `end` `""` with `all_day` means one day. A change is refused if what is kept no
  longer fits: the stored end, the `UNTIL` of the stored `rrule`, or excluded or added dates (`EXDATE`, `RDATE`). So is
  an event with overrides of single occurrences (`RECURRENCE-ID`) or other components.
- Task: a task with recurrence, alarms, attachments, or extension properties is refused. Stored `DTSTART`, `LOCATION`,
  and `URL` are kept, as is the parent relation; `parent_uid` is accepted only on create. A named `status` also sets or
  removes the completion time and a percent of 100; `percent` of a completed task needs `status` too; a named `due` must
  fit the stored start.
- Contact: the stored lines of omitted fields are copied unchanged, `NICKNAME` and `CATEGORIES` among them. A card with
  a photo, a group kind, another property Qatlas does not model, or a kept quoted-printable value is refused. Only
  `VERSION`, `UID`, `FN`, `N`, `EMAIL`, `TEL`, `ADR`, `ORG`, `TITLE`, `BDAY`, `NOTE`, `URL`, `PRODID`, `REV`,
  `NICKNAME`, and `CATEGORIES` count as modeled.

**Delete.** A calendar holds events and tasks together, so `delete` first reads the object with one GET. It sends one
DELETE with `If-Match` only if the object is of the kind of the tool (an event tool never deletes a task, and the
reverse) and still carries the etag. An event with overrides of single occurrences may be deleted. The deletion is for
good; Qatlas offers no restore.

**Entity tags.** A web server in front of the service may report a strong tag as weak (`W/"..."`). Qatlas drops the
`W/` when it reports and compares a tag, and `If-Match` always sends the strong form, so the server decides. If the
server sends no tag on the read before a change, Qatlas does not refuse; the server decides on `If-Match`.

**Invitations.** The server may send attendees an invitation when an event with attendees is created, a change when it
is replaced, and a cancellation when it is deleted. Qatlas sends no mail itself.

**Unclear result.** A change is sent once and never repeated. A changed tag (HTTP 412) is a failed precondition with
nothing changed: read the object again. If the result stays open (timeout, interrupted connection, a 5xx answer, an
unexpected status), the error says the change may have taken effect: read the object before repeating anything. A 403
is reported as a permission error.

## Limits

A multi-status answer is read up to 1 MiB, at most 500 nodes, nested at most 16 levels. A GET answer is read up to
64 KiB. A path has at most 16 segments of at most 255 bytes. Discovery sends up to four requests per kind, more
with redirects, before the actual request. Answers beyond a cap are refused instead of cut.

## Errors

| Class | Cause |
| --- | --- |
| `auth` | the user name or password was rejected or is unusable |
| `permission` | the account may not read or change the location |
| `not-found` | the account holds no such location |
| `unreachable`, `tls`, `timeout` | the server could not be reached, its certificate was not trusted, or it did not answer in 30 seconds |
| `rate-limited` | the server or a local limit asks to wait |
| `no-service` | the address serves no calendars or contacts, or not the kind asked for |
| `foreign-server` | the server points to another server or to an address that is not `https` on the same host |
| `invalid-provider-response` | the answer broke the shape, bounds, or path binding |
| `provider-error` | every other rejection, such as a refused redirect, a changed etag, or an object of another kind |

The text of a server answer never reaches the message; it goes apart in the `provider` field of the error detail.
Remedies are in [Fixing errors](setup.md#fixing-errors).

## Untrusted data

Names, descriptions, and colors of collections come from the server and are untrusted data of the class
`dav-collections`. Events are of the class `dav-events`, tasks of `dav-tasks`, and contacts, which are personal data,
of `dav-contacts`. Qatlas bounds them and never renders, follows, or executes anything derived from them.

## Boundary

This provider does not share a calendar or address book, does not change targets, does not write raw iCalendar or
vCard text, does not follow a redirect outside discovery, and does not accept a free URL, method, or header from a
tool argument. A write is one request, never repeated. The address is set by a person, never by an agent.

---
description: >
  Describes Nextcloud CalDAV tools and their safety boundaries.
type: knowledge
edit: shared
created: 2026-10-23
updated: 2026-12-23
---

# Nextcloud calendar

Group `calendar`: calendars, events, tasks, and trash.

The CalDAV group `calendar` needs a `calendar` target; an unbound calendar is refused locally, unnamed. Only direct
children of the calendar home and of a bound calendar count, never subscriptions, scheduling, or trash collections.
Profile `calendar` reads events and tasks; `events` adds creating events and replacing one by `etag`. Changes need
`confirm`, deleting and sharing a tools list. Writing tasks, calendar management and sharing, and `calendar.trash.*` are
in no profile. A task is replaced only if Qatlas can write all of it. The trash covers bound calendars only: another
calendar's entry is neither listed nor counted, and refused like a missing one; whole calendars are not restored.
An excluded calendar is neither listed nor reachable (events, tasks, shares, and changes answer as for a missing
calendar), and its trash entries are treated like those of an unbound one; see [Exclusions](README.md#exclusions).
Sharing gives one user or group access to an own calendar, never by link, e-mail, or team; Nextcloud ignores an
unknown recipient, so check `shares` of `calendar.calendars.list`.
`calendar.calendars.create` takes all settings in its one MKCALENDAR; `calendar.calendars.update` changes only name
and colour. `timezone` is turned into a VTIMEZONE that lists the offset changes from 1970 to 2037. Older Nextcloud
versions ignore settings they do not know without an error: default alarms need Nextcloud 34,
`disable_alarm_notifications` needs 36. Of these settings `calendar.calendars.list` reports only description and time
zone.

`calendar.events.list` reports the same fields per event as `calendar.events.get`, with the limits and the `overrides`
rule of [infomaniak.dav](../infomaniak.dav/README.md#events).
`calendar.events.create` takes `alarms`, `categories`, `url`, `transp`, and `class` with the forms of
[infomaniak.dav](../infomaniak.dav/README.md#writing-events).
`calendar.tasks.create` also takes `start`, `location`, and `url`. `start` has the form of `due`; with both, they are
both dates or both times and `due` is later. The read tools do not report them.
`calendar.events.update` and `calendar.tasks.update` take the same fields. Every optional field a call omits stays as
stored, with its parameters, and an empty value removes it: `""`, `[]` for lists, `{}` for `organizer`, `0` for
`priority` and `percent`. Events follow [infomaniak.dav](../infomaniak.dav/README.md#writing-events). For tasks, a
named `status` also sets or removes the completion time and a percent of 100; `""` removes the status; `percent` of a
completed task needs `status` too; and a named `start` or `due` must fit the other one.

Of `calendar-timezone` only the TZID is reported; the VTIMEZONE rule definition is not evaluated or passed on.
Vendor properties such as `getctag`, `calendar-color`, `calendar-order`, and `schedule-*` are not standards and are
not read; only `oc:invite` is, as `shares`.

Event filters only narrow the answer; every href keeps its calendar binding, and the list never sends `nresults`: all
hits are sorted before the cut at `limit`. An unsupported collation is a request error; `calendar.calendars.list`
names the supported ones. `limit-recurrence-set` is not offered: without `expand` the list reports only the main
component of a series; `expand` has the server resolve it over the range into one entry per occurrence with
`recurrence_id`, and `limit` counts occurrences.

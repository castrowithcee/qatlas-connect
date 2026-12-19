---
title: Filters and the time shown
order: 2
keywords: [filter, mode, day, range, all, date, calendar, way, client, tool, connection, effect, result]
screens: [logs/filter, logs/date]
---
# Filters and the time shown

Filters decide which rows of the log you see. They delete nothing.

## The filters

- `Mode`: `Day` shows one day, `Range` several days in a row, `All` everything that is kept.
- `Date` or `Range`: which days. With `All` it is not there.
- `Way`: how a call came in, such as `CLI` for the command line or `MCP` for an agent program.
- `Client`, `Tool`, `Conn` and `Result`: the agent program, the action, the connection and the result.
- `Effect`: the kind of action, such as `read` or `delete`.

Several filters count together: only what fits all of them stays. `all` switches a filter off.

## Choosing

- {filter} goes to the filters. Where the window is narrow, they open as a list of their own.
- {left} and {right} change the marked filter, {enter} opens its values to pick from. {next} goes to the next filter.
- In the list of its own, {enter} applies your choice and {back} drops it. Above the table a change counts at once.

## Choosing days

{enter} on `Date` or `Range` opens a form with a calendar.

- Type a date as `2027-03-31`, or press {enter} on the field and pick a day. {pageup} and {pagedown} turn to another month, {home} goes to today.
- For a range fill in `from` and `to`. `from` may not be later than `to`.
- {save} applies the days. {back} leaves the old ones.

Days count in the time zone of your computer. Days older than the log is kept are empty.

More on this: `qconnect help keys`.

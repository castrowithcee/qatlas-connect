---
title: Activity, the log of all calls
order: 7
keywords: [activity, logs, log, calls, agent, table, status, result, verified, unverified, damaged, altered, empty, search]
screens: [activity, activity/list, activity/empty]
---
# Activity, the log of all calls

Here you see what your agents, the AI programs that work for you, and you yourself did through your connections. Each action is one row, changes to a connection too. The log never holds what was sent or received, nor a secret. You cannot change or delete anything here.

At first you see today. `No entries` often only means that nothing happened today: choose another time with {filter}.

## The columns

- `STATUS` says whether the entry can be trusted, see below.
- `WAY`: `CLI` is the command line, `MCP` the way agent programs use.
- `CLIENT`: the agent program, where it gave its name.
- `TOOL` and `CONNECTION`: which action ran, and through which connection.
- `RESULT`: `ok`, or a short name of the error, such as `timeout`.
- `RESP.` and `DUR.`: the size of the answer and how long it took.

## The status

- `✓ verified`: the entry is unchanged.
- `? unverified`: the program cannot check it, because the vault, the protected store for your secrets, is locked or not encrypted, or was when the entry was written. That is usual and no alarm.
- `✗ altered`: the entry or one beside it does not fit. The file was changed later, or a line in its middle cannot be read. If you cannot explain it, look through your connections and approvals.
- `⚠ damaged`: a line of the file cannot be read, usually because a crash or a full disk cut it off while it was written. The next entry closed it with a note, and the log goes on from there. The rest of the chain is intact.
- `… gap`: entries are missing that should be there.

## Keys

- {enter} opens the marked entry. {search} searches the rows, {back} clears the search.
- {filter} narrows the rows, see the page on filters.
- {summary} and {sessions} show how much data the calls needed, see the page on sums.
- {next} moves between the tabs `Table`, `Activity` and `Details`, the filters and the rows.

How many days are kept is a vault setting, usually 90.

More on this: `qconnect help keys`.

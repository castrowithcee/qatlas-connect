---
title: Sums and days at a glance
order: 3
keywords: [summary, MCP sessions, tokens, size, bytes, heatmap, activity tab, details tab, p50, p95]
---
# Sums and days at a glance

Besides the rows, the log has three views that add them up. All of them count only the calls your filters and your search leave.

## The summary

{summary} shows for each tool how often it ran and how large its answers were. An agent, an AI program that works for you, has to read every answer, and large ones cost time and money.

- `CALLS`: how often the tool ran.
- `~TOK`: the estimated size of all answers together in **tokens**, the pieces of text an AI program counts and pays in. `MAX` is the largest single answer.
- `P50`: half of the answers were at most this large. `P95`: 95 of 100 were.
- `NO SIZE`: calls whose size was not recorded.

## MCP sessions

{sessions} adds up what each agent exchanged with this program from its start to its end. **MCP** is the way agent programs call tools. Only calls that came in this way appear. The numbers are estimates and do not include what the agent itself thinks or writes.

In both views {back} returns to the rows.

## The tab Activity

It shows a cell for each day: the darker, the more calls. The line above counts the calls, the share that worked and the errors.

- `×`: before the time that is kept, so nothing is known about the day.
- `✗`: the day has entries that were changed afterwards.
- `⚠`: a line of that day could not be read, and a note closes it.
- `…`: entries are missing that day.

The tab `Table` shows the rows again. The tab `Details` holds the summary and the sessions.

More on this: `qconnect help keys`.

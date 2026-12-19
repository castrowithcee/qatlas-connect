---
title: One entry of the log
order: 1
keywords: [log entry, detail, status, sequence, request, response, effect, result, duration, retention cut]
screens: [activity/detail]
---
# One entry of the log

Everything the log knows about one action. What was asked and answered is never stored, so it cannot be shown either.

- `status`: whether the entry is unchanged, with the reason in brackets. `unverified` is usual without an encrypted vault, the protected store for your secrets. `altered` means that the file was changed after it was written, or a line in its middle cannot be read and no note closes it.
- `UTC file` and `sequence`: the file of the day, by world time, and the number of the entry.
- `way` and `client`: how the call came in, and from which agent program.
- `tool` and `connection`: what ran, and through which connection.
- `effect`: the kind of action, such as `read` or `delete`.
- `result`: `success`, or the short name of the error. `policy-denied` means that this program refused the call, because your settings do not allow it.
- `duration`: how long it took. `request` and `response`: the sizes, where they were recorded.

An entry `damaged line closed` is no call either. It says that the line before it cannot be read, for example because a crash cut it off. That line has the status `damaged`.

An entry `retention cut` is no call. It says that older days were deleted on purpose, as the vault settings ask.

## Keys

- {back} returns to the rows.
- {up} and {down} scroll, {search} searches the text.
- {copy} copies the text, for example to ask somebody for help. It holds names of your connections, but no secret.
- The other buttons at the foot switch long lines and line numbers on or off.

If a call is strange to you, look for others of the same connection: go back and choose it with {filter}. To stop it, set the connection to disabled in its form, in the area Connections.

More on this: `qconnect help keys`.

---
title: Show or revoke a token
order: 6
keywords: [token, value, reveal, agent.env, revoke, delete, covers nothing, expired]
screens: [access/tokens/detail, dialog:AskRevoke]
---
# Show or revoke a token

**Whoever has the value can approve what its models allow, every program that can read it included.** A token keeps an agent from mistakes and from helping itself to more. It does not stop a program that is made to get around it.

## The page

- `status`: `valid` or `expired`.
- `value`: hidden. {reveal} shows it, and hides it again. The passphrase may be asked first. Reveal it only when nobody else can see your screen.
- `models`: the connections that set its limits. A warning names one that covers nothing now, because it was renamed, deleted, switched off or has expired, is not approved, or its credential was stored anew or moved out of the vault.

## Giving it to an agent

Copy the value into the file `.qatlas/local/connect/agent.env` in the folder the agent works in, as the line `QCONNECT_AGENT_TOKEN=` followed by the value. The same file in your home folder counts for all folders. This program never writes the token anywhere itself. Keep the file out of everything you share or publish.

## Revoke agent token?

{delete} here or on the list asks this.

- {yes} makes the token useless at once, for all agents that have it. That cannot be undone. A new token has a new value.
- {no}, {back} or {enter} keeps it.

What the agent approved with it before stays approved. Check those connections in the area Connections if you do not trust it any more.

Revoke a token you no longer need or whose value somebody else may have seen. Choose {no} if an agent still works with it: its approvals would wait for you again. The connections that are approved go on working.

{back} on the page returns to the list.

More on this: `qconnect help vault token`.

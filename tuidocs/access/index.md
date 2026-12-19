---
title: Access
order: 5
keywords: [access, area, tokens, approvals, requests, agent, rights]
screens: [access]
---
# Access

Here you decide what an **agent**, an AI program that works for you, may do with your connections beyond what you set up. The area has two tabs. {left} and {right} choose one on the tab line.

- **Approvals** lists what waits for your decision: requests of agents for more or fewer tools or for a new connection, and connections that were changed and may not use their secrets until you approve them.
- **Tokens** lists the **agent tokens**. With one, an agent may approve a changed connection itself, within limits you set.

## What an agent can do without you

It can use the connections that are set up and approved. It can ask for more, and it can edit the configuration file if it has access to your files. While the vault, the protected store for your secrets, is encrypted, a changed connection that reads from it gets no secret until you or a token approve it. With an unencrypted vault, or with secrets in the system keyring or in environment variables, there is no such check.

## Where to start

- The Overview says how many requests and approvals are open.
- If you are not sure about an entry, leave it open. Nothing happens until you decide. Only a request expires, after 14 days.
- Tokens are optional. Without one, every approval waits for you, and that is the careful choice.

More on this: `qconnect help vault approve`.

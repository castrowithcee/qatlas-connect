---
title: Create an agent token
order: 5
keywords: [new token, create, name, models, expires, limits, date]
screens: [access/tokens/form]
---
# Create an agent token

With an **agent token**, an agent, an AI program that works for you, may approve new, changed and deleted connections without you. This form sets how far that goes.

- `name`: what the token is for, such as the agent or the customer. Letters, digits, `-`, `_` and `.` are allowed.
- `models`: {enter} opens the list of your connections, {space} ticks one. Offered are those whose credential is stored in the vault.
- `expires`: a date such as `2027-03-31`. The token stops working at the start of that day. Empty means that it never expires.

## What a model allows

The agent may approve a connection that uses the same service and the same credential as the model and goes no further than it in everything else: what it may do, its tools, its targets and its folders. It can never approve a change to the model itself.

So the token is as strong as its models. Tick a connection that may only read, and the agent can approve only reading ones. Tick one that may delete, and the agent can approve more of that kind without asking.

- Choose as few and as narrow models as the task needs.
- Set an expiry if the task has an end.

## Keys

- {save} creates the token. The passphrase may be asked first. Afterwards the token opens with its value hidden, and you put it where the agent finds it.
- {back} leaves and asks first if you typed something. No token is created.

A token cannot be changed later. To change it, copy it with {clone} on the list of tokens and revoke the old one there with {delete}.

Leave the form if you only want the agent to use a connection. It needs no token for that.

More on this: `qconnect help vault token`.

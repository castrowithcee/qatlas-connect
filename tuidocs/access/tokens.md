---
title: The list of agent tokens
order: 4
keywords: [tokens, agent token, list, empty, models, expires, covers nothing, expired]
screens: [access/tokens, access/tokens/list, access/tokens/empty]
---
# The list of agent tokens

When a connection that reads from the encrypted vault is changed outside this program, it gets no secret until it is approved. Usually you do that yourself under Approvals. An **agent token** is a key with which an agent, an AI program that works for you, may do it itself, within limits you set.

You do not need a token for an agent to use your connections. Create one only if an agent is to change connections without waiting for you each time.

## The list

- `NAME`: your name for it, with a warning behind it if something is wrong.
- `EXPIRES`: from when it no longer works.
- `MODELS`: the connections that set its limits. A token may approve only what reaches no further than one of them.

A warning such as `expired` or `1 model covers nothing` means that the token, or this model, approves nothing any more. Nothing is in danger then, only the approvals wait for you again. Open the token to see the reason.

## Keys

- {enter} shows a token, its value still hidden.
- {new} creates one. {clone} starts from the marked one.
- {delete} revokes it, after a question.

## When the list is empty

- Without an encrypted vault there are no tokens. Set a passphrase in Settings under Vault.
- If the vault is locked or not yet open in this window, {enter} asks for the passphrase.
- A token needs a connection as its model whose credential is stored in the vault. Without one, the list says so.

More on this: `qconnect help vault token`.

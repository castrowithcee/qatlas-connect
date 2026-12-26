---
title: Decide on a request
order: 3
keywords: [request, tools, accept, decline, block, reason, limited time, duration, add effects, tools list, create connection, remove tools]
screens: [access/approvals/request]
---
# Decide on a request

An agent, an AI program that works for you, asks for a change to your connections. Nothing has changed yet. The `reason` was written by the agent and nobody checked it: read it as a wish. Accept only what fits a task you gave it.

## Tools to add or remove

All tools are ticked. {space} changes one or, on a heading, its group, {tickall} all of them. An answer counts for the ticked tools. The others stay open.

- {yes} accepts: the connection offers these tools, for good or for a limited time, or no longer offers them. With an encrypted vault, the protected store for your secrets, the change is approved in the same step if the connection was not already open. If it was open already, for example because something else in it changed, it stays open under Approvals, and the view and the message afterwards say so.
- {decline} declines: nothing changes. The agent may ask again.
- {block} blocks: nothing changes, and the agent may not ask for these tools on this connection again. You lift it in the form of the connection. There is no block when tools are to be removed.
- {back} decides nothing. The request stays open until it expires.

Look closely at tools that delete, send or manage something.

## The question after accepting

{enter} accepts the marked way, {back} goes back without a change. The first two ways below come when the connection offers tools by **effect**, by kinds of action such as read or delete.

- `Add the effects`: allows the whole kind of action, so usually more tools than asked for, and later ones too.
- `Switch to a tools list`: allows what is offered today plus the ticked tools, and nothing new by itself. This is the narrower of the two.
- `Permanently`: puts the ticked tools into the tools list of the connection.
- `For a limited time`: you choose a duration, such as ten minutes to delete one page. The time runs from accepting. Then the tools are refused again by themselves, and everything else stays as it is. Before you accept, you see the tools and the end.
- `Not included` names a tool that a group with a star, such as `wiki.pages.*`, does not cover. It has to be requested by its own name.
- For a removal it says how many tools are left. A tool offered for a limited time ends at once.

## A new connection

You decide on it as a whole.

- {yes} opens the guided setup, filled in with the name, the targets and the tools. You choose the service and the login yourself, can change everything, and nothing exists until you save. If you cancel there, the request stays open.
- {decline} closes the request.

More on this: `qconnect help requests`.

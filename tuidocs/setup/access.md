---
title: Step 5, Access
order: 5
keywords: [access, profile, tools, effects, by effect, selected tools, rights]
screens: [setup/access]
---
# Step 5, Access

Here you decide what an agent may do through the connection. A **tool** is one action of the service, such as listing files. An **effect** is what a tool does to data: read, create, update, delete or execute.

- `profile`: a named starting selection of tools. The setup starts on the profile the provider recommends, with its tools already ticked. A profile is only a preselection. The ticks are what is saved, and they do not narrow what the credential itself may do at the provider.
- `tools`: how many tools are ticked, such as `19 of 68`. {enter} opens the tool list to tick more or fewer.
- `access`: how the connection offers tools.
  - `by effect` offers every tool of the effects you tick in `effects`, also tools a later version adds, but never one marked `(listed only)`. The list only shows such a tool. It is offered only once you tick it yourself under `selected tools`.
  - `selected tools` offers exactly the tools ticked, and none ticked offers no tool at all.

- `effects`: only with `by effect`. {left} and {right} choose a kind of action, {space} ticks it: `read`, `create`, `update`, `delete` and `execute`.

Choosing another profile replaces your ticks. If you changed them by hand, you are asked first. The question names exactly what the profile selects.

{save} checks the step and goes on to the summary. {back} goes back to step 4.

You can change the selection later in the form of the connection.

More on this: `qconnect help configuration`.

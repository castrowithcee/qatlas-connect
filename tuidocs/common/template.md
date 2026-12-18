---
title: Start from a template
order: 5
keywords: [template, copy, existing, empty, new, guided setup, clone]
screens: [choose/template]
---
# Start from a template

This list asks how a new entry or the guided setup starts, when there is already an entry to copy from. It opens after {new} on a list, or after {setup}.

- **empty** starts with a blank form.
- **from existing** shows your entries. Typing narrows them. {enter} on one opens a new form filled from it. In the guided setup you copy a connection.

What is copied: a connection takes everything but its name. A credential takes only where its secrets are stored, never a secret value. A token takes its models and a future expiry. Check the name before you save, because you pick it yourself.

In Credentials, {new} first asks whether you want a credential or a payload secret. That is a list with two rows, and it works the same way.

{enter} chooses the marked row. {back} goes from the entries back to the two rows, and from there closes the list without starting anything.

More on this: `qconnect help keys`.

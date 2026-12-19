---
title: Questions after the import
order: 7
keywords: [import, approve, delete file, plain text, not now, keep]
screens: [import/approve, import/delete]
---
# Questions after the import

The import is written at this point. Neither answer undoes it.

## Approve the imported connections now?

Comes with an encrypted **vault**, the protected store for your secrets. It gives a connection its secrets only once you have approved it. The connections in question are listed above.

- {yes} approves the listed ones as they were imported. One that changed in another way too stays open, and the result names it. **Agents**, the AI programs that work for you, can use them from then on.
- {no} or {back} approves none. They stay in the list under Access, Approvals, and you can look at and approve each one there.

Say no if the file comes from somebody else, or if you did not read the preview closely. Approving one by one takes a little longer, but then you see the address, the tools and the folders of each connection.

## Delete the file?

Comes when the file held secrets in readable form. The question names it.

- {yes} deletes the file. That cannot be undone, but its content is imported.
- {no} or {back} keeps it. Then your passwords and keys go on lying readable in that file.

Yes is right nearly always. Say no only if you want to import the same file somewhere else in a moment, and delete it yourself afterwards.

Only this one file is deleted. Copies on the other computer, on a USB stick, in mails or backups stay.

More on this: `qconnect help configuration`.

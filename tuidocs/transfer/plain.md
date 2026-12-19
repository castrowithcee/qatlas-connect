---
title: Write secrets unencrypted?
order: 2
keywords: [plain text, unencrypted, secrets, warning, readable, delete]
screens: [export/plain]
---
# Write secrets unencrypted?

**After a yes, the file holds your passwords and keys in readable form.** Anyone who can read the file can use them: other programs on this computer, anyone you send it to, and whoever finds it in a backup or a synchronised folder.

- {yes} goes on with an unencrypted file. Nothing is written yet: the name of the file and the preview follow.
- {no} or {back} returns to the choice before. Nothing is written.

## When to say no

Nearly always. The encrypted way brings the same secrets along and costs you only an export passphrase, a password for this one file. Choose {no} and then `with secrets, encrypted with an export passphrase`.

Yes makes sense only if the file never leaves a place you trust and you delete it at once.

## If you do it anyway

1. Write it into a folder that is not synchronised and not part of a backup.
2. Move it on a way that others cannot read, not by mail or chat.
3. Delete it right after the import, on both computers. The import asks about it, but deletes only the file it has read.

If the file did get into the wrong hands, get new passwords and keys from your services. Deleting it then no longer helps.

More on this: `qconnect help configuration`.

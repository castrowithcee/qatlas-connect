---
title: Import, the file and the mode
order: 5
keywords: [import, file, paste, mode, create, merge, overwrite, existing entries, replace]
screens: [import/file, import/mode, dialog:ImportFileTitle]
---
# Import, the file and the mode

An import takes over entries from a file that an export wrote. Import only files you made yourself or whose sender you trust: a connection decides which address your passwords are sent to and what an **agent**, an AI program that works for you, may do.

## The file

Type the name of the file with its folder, such as `~/connections.yaml`. `~` stands for your own folder. {next} completes a folder or name.

Or paste the text of a copied export into the line. The program notices it by itself.

- {save} or {enter} goes on. If the file is encrypted, its passphrase is asked next.
- {back} leaves the import. Nothing is changed.

## The mode

It says what happens when an entry of the same name exists here. Names decide, not contents.

- `create`: stops if even one name exists already. The careful choice for a fresh installation.
- `merge`: adds only what is missing. What you have stays as it is, even if the file says something else.
- `overwrite`: replaces your entry with the one from the file. Your own changes to it are lost. If the file brings a secret for it, that replaces yours too.

- {save} or {enter} shows the preview of the marked mode. Nothing is written yet, so you may try each mode.
- {back} goes a step back.

Choose `overwrite` only if the file is newer and better than what you have. Make an export of your own first if you are not sure.

More on this: `qconnect help configuration`.

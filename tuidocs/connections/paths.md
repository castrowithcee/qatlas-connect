---
title: Paths and directories
order: 7
keywords: [paths, projects, directories, uploads, downloads, files, add path, remove, folder, completion]
screens: [paths, dialog:PathAddTitle, dialog:PathAddDirTitle, dialog:PathEditTitle, dialog:PathEditDirTitle, dialog:AskRemovePath]
---
# Paths and directories

This list holds folders of your computer. It serves three rows of the form of a connection:

- `paths`: the connection is offered only in projects inside these folders. A project is the folder an agent works in. With none, every project gets it. The empty list says `none: every project`.
- `uploads`: the folders from which tools may read files to upload them to the service. `downloads`: the folders to which they may write files from the service. A folder gives access to it and everything below. The empty list says `none released`, and then no local file is released.

A path is absolute or starts with `~/`, such as `~/projects/family-photos`.

## The list

- {new} adds a path. {enter} or {edit} edits the marked one. On an empty list {enter} adds the first.
- {delete} removes the marked path after asking.
- {copy} copies the marked path. {up} and {down} move.
- {save} keeps the list and saves the whole form. {back} closes an unchanged list. With changes, it asks first.

## Typing a path

A dialog with the title `Add path`, `Edit path`, `Add directory` or `Edit directory` takes the path as text. It suggests the folders below what you typed, never files, and {next} completes the suggestion. With nothing typed, it suggests the folder where you started the program.

- {enter} takes the path into the list. A slash at the end is dropped.
- {save} takes it and saves the form.
- {back} cancels the entry, and asks first if you typed something.

A path that is neither absolute nor starts with `~/`, or one that is in the list already, stays typed with the reason. The program does not check that the folder exists.

## The question before removing

It names the path. {yes} removes it. {no}, {back} and {enter} keep it. Nothing is saved until you save the form.

More on this: `qconnect help configuration`.

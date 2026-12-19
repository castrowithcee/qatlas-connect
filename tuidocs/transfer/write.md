---
title: Export, file, preview and result
order: 4
keywords: [export, file, name, folder, preview, write, copy, result, warning, missing]
screens: [export/target, export/preview, export/result, dialog:ExportFileTitle]
---
# Export, file, preview and result

## The file

Type a name for the file, with its folder if you like, such as `~/connections.yaml`. `~` stands for your own folder. While you type, matching folders appear: {up} and {down} mark one, {next} takes it over.

- {save} or {enter} goes on to the preview.
- {back} goes a step back. Nothing is written.

A file that exists is never replaced. Choose another name then. The new file can be read only by your user account, as long as you do not copy or move it elsewhere.

## The preview

It names the file and what goes along. For a service or credential you did not tick yourself, it names the connection that needs it. Secrets are named, never shown. Look for a line `warning`: it tells you when secrets would be readable in the file.

- {save} writes the file, or hands the text to the clipboard.
- {back} goes a step back. Nothing has been written up to now.

Go back if an entry is listed that the other person or computer should not know.

## The result

The last screen says what was written. `missing` names a secret you asked for that is not stored here. `without` names credentials whose secret you have to enter on the other computer.

After copying, paste the text soon into the import of the other window. The terminal does not say whether the copying worked. If the text arrives cut off, the import refuses it. Export to a file then.

{enter} or {back} closes the export.

More on this: `qconnect help configuration`.

---
title: Update und Neustart
keywords: [Update, installieren, neue Version, Release, Neustart, verwerfen, Tresor, Agents, Prüfsumme]
---
# Update und Neustart

Diese Seite zeigt die laufende Version des Programms und ob es eine neuere gibt.

- `Version`: was jetzt läuft.
- `Release`: die neuere Version, oder warum sich das Programm nicht selbst aktualisieren kann.
- `Update installieren`: {enter} fragt erst und installiert dann. {update} tut dasselbe von der Übersicht und von jeder Liste der anderen Bereiche aus.
- `Version wählen`: eine bestimmte Version, auch eine ältere, siehe die nächste Seite.

## Aktualisieren?

- {yes} lädt die neue Version, prüft, dass sie echt und vollständig ist, und setzt sie ein. Scheitert die Prüfung, ändert sich nichts. Deine Connections und Secrets bleiben.
- {no} oder {back} installiert nichts. Du kannst jederzeit aktualisieren.

Was mit einem offenen **Tresor** geschieht, der geschützten Ablage für deine Secrets, hängt vom `Update-Verhalten` in seinen Einstellungen ab: Entweder arbeiten Agents, die KI-Programme, die für dich arbeiten, einfach weiter, oder er wird gesperrt und du gibst danach die Passphrase ein. Unter Windows wird er immer gesperrt. Die Frage sagt, wie viele andere laufende Kopien dieses Programms betroffen sind.

Sag Nein, solange ein Agent mitten in etwas Wichtigem ist, und aktualisiere später.

## Neu starten?

Die neue Version wirkt erst nach einem Neustart dieses Programms. Meist startet es sich selbst neu. Es fragt, wenn du etwas getippt hast, das nicht gespeichert ist.

- {yes} startet sofort neu. **Was du getippt und nicht gespeichert hast, ist verloren.**
- {no} oder {back} macht in der alten Version weiter. Speichere deine Eingaben, beende das Programm mit {quit} und starte es wieder.

Wähle {no}, wenn du das Getippte noch brauchst.

Mehr dazu: `qconnect help update`.

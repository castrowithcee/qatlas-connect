---
title: Pfade und Verzeichnisse
keywords: [Pfade, Projekte, Verzeichnisse, Uploads, Downloads, Dateien, Pfad hinzufügen, entfernen, Ordner, Vervollständigung]
---
# Pfade und Verzeichnisse

Diese Liste enthält Ordner deines Computers. Sie bedient drei Zeilen im Formular einer Connection:

- `Pfade`: Die Connection wird nur in Projekten innerhalb dieser Ordner angeboten. Ein Projekt ist der Ordner, in dem ein Agent arbeitet. Ohne Eintrag bekommt jedes Projekt sie. Die leere Liste sagt `keine: jedes Projekt`.
- `Uploads`: die Ordner, aus denen Tools Dateien lesen dürfen, um sie zum Service hochzuladen. `Downloads`: die Ordner, in die sie Dateien vom Service schreiben dürfen. Ein Ordner gibt Zugriff auf sich und alles darunter. Die leere Liste sagt `keine freigegeben`, und dann wird keine lokale Datei freigegeben.

Ein Pfad ist absolut oder beginnt mit `~/`, etwa `~/projects/familienfotos`.

## Die Liste

- {new} fügt einen Pfad hinzu. {enter} oder {edit} bearbeitet den markierten. Auf einer leeren Liste fügt {enter} den ersten hinzu.
- {delete} entfernt den markierten Pfad nach einer Rückfrage.
- {copy} kopiert den markierten Pfad. {up} und {down} bewegen.
- {save} behält die Liste und speichert das ganze Formular. {back} schließt eine unveränderte Liste. Bei Änderungen fragt es vorher.

## Einen Pfad tippen

Ein Dialog mit dem Titel `Hinzufügen: Pfad`, `Pfad bearbeiten`, `Hinzufügen: Verzeichnis` oder `Verzeichnis bearbeiten` nimmt den Pfad als Text. Er schlägt die Ordner unterhalb des Getippten vor, nie Dateien, und {next} vervollständigt den Vorschlag. Ist noch nichts getippt, schlägt er den Ordner vor, in dem du das Programm gestartet hast.

- {enter} nimmt den Pfad in die Liste. Ein Schrägstrich am Ende wird entfernt.
- {save} nimmt ihn auf und speichert das Formular.
- {back} bricht die Eingabe ab und fragt vorher nach, wenn du etwas getippt hast.

Ein Pfad, der weder absolut ist noch mit `~/` beginnt, oder einer, der schon in der Liste steht, bleibt mit der Begründung getippt stehen. Das Programm prüft nicht, ob der Ordner existiert.

## Die Frage vor dem Entfernen

Sie nennt den Pfad. {yes} entfernt ihn. {no}, {back} und {enter} behalten ihn. Gespeichert wird erst, wenn du das Formular speicherst.

Mehr dazu: `qconnect help configuration`.

---
title: Im Tresor gefundene Umbenennungen
keywords: [gefundene Umbenennungen, übernehmen, abschließen, zurücksetzen, Hinweiszeile, Tresor, von Hand umbenannt, unfertig, mehrdeutig]
---
# Im Tresor gefundene Umbenennungen

Der Tresor, der geschützte Speicher für deine Secrets, führt Einträge unter dem Namen eines Credentials oder einer Connection. Benennst du einen Eintrag von Hand in der Konfigurationsdatei um, oder blieb eine Umbenennung auf halbem Weg stehen, hält der Tresor noch den alten Namen. Dann erscheint unten in der Liste der Connections, Credentials oder Freigaben (der Erlaubnisse, aus dem Tresor zu lesen) eine Hinweiszeile. {enter} darauf öffnet diese Liste.

## Die Liste

Sie zeigt für jeden Fund `ART`, `NAME`, `NEUER NAME` und `STATUS`:

- `von Hand umbenannt`: Die Konfiguration hat den neuen Namen schon, der Tresor den alten.
- `unfertig`: eine Umbenennung, die stehen blieb, bevor sie fertig war.
- `mehrdeutig`: Der Tresor könnte zu mehr als einem Eintrag gehören. Es wird nichts vorgeschlagen. Prüfe es von Hand.

Unter den Zeilen wird der markierte Fund in wenigen Sätzen erklärt. Ist der Tresor gesperrt, sagt das die Hinweiszeile zuerst, und {lock} entsperrt ihn.

## Tasten

- {up} und {down} wählen einen Fund.
- {enter} handelt darauf. Bei einer Umbenennung von Hand übernimmt es sie, sodass der Tresor der Konfiguration folgt. Bei einer unfertigen schließt es die Umbenennung ab.
- {revert} setzt ein Credential unter seinen alten Namen zurück. Das geht nur bei der unfertigen Umbenennung eines Credentials.
- {back} schließt die Liste.

Übernehmen, Abschließen und Zurücksetzen zeigen zuerst den Probelauf der Umbenennung, siehe die Seite zum Umbenennen, und ändern nichts, bis du bestätigst. Ein verschlüsselter Tresor fragt vorher nach seiner Passphrase, wenn du sie in diesem Fenster nicht erst kürzlich eingegeben hast.

Mehr dazu: `qconnect help configuration`.

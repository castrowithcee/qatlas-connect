---
title: Tools auf Zeit freigeben
keywords: [auf Zeit, befristet, Dauer, freigeben, verlängern, beenden, bis, Tool]
---
# Tools auf Zeit freigeben

Eine Connection kann ein einzelnes **Tool**, also eine Aktion eines Services, bis zu einem Zeitpunkt anbieten, den du wählst. Soll dein Agent heute eine Seite löschen, gibst du das Tool zum Löschen für zehn Minuten frei. Danach ist es von selbst wieder gesperrt, und alle anderen Tools bleiben unverändert.

## Die Liste

Sie öffnet sich mit {enter} auf der Zeile `Auf Zeit` im Formular einer Connection. Tippen engt sie ein. Die Spalte `AUF ZEIT` sagt zu jedem Tool:

- nichts: Die Connection bietet es nicht an.
- `noch 13m`: So lange wird es noch angeboten. Steht dahinter `über` und ein Name mit Stern wie `wiki.pages.*`, gibt dieser Eintrag es zusammen mit anderen frei. Deine Änderung gilt dann für alle davon.
- `dauerhaft`: Es gehört zur Auswahl. Um es zu befristen, nimm es dort zuerst heraus.
- `⊘ blockiert`: Ein Agent darf es nicht bei dir anfordern. Du kannst es trotzdem auf Zeit freigeben, und die Blockierung bleibt.
- `10m ab Speichern` oder `endet beim Speichern`: deine Änderung, die noch nicht gespeichert ist.

## Eine Dauer wählen

- {enter} auf einem Tool öffnet die Dauern, auch wenn es schon auf Zeit angeboten wird. Die neue Dauer ersetzt dann die alte.
- `Eigene Dauer` fragt nach deiner eigenen, etwa `45m`, `2h30m` oder `3d` für drei Tage.
- `beim Speichern beenden` beendet die Freigabe vorzeitig. `Änderung zurücknehmen` verwirft, was du hier gewählt hast.

## In einer Anfrage

Nimmst du die Anfrage eines Agents auf Zeit an, öffnen sich dieselben Dauern. Die Zeit läuft dort ab dem Annehmen, und du musst nichts weiter speichern.

## Behalten und speichern

- {save} behält deine Änderungen in der Zeile. {back} schließt die Liste und fragt vorher, wenn du etwas geändert hast.
- {save} im Formular speichert sie. Erst dann beginnt die Zeit zu laufen. Das Speichern gibt die Connection auch gleich frei, außer sie wartete schon vorher auf eine Freigabe.

Hakst du ein Tool in `Tools` an, das gerade befristet ist, wird es dauerhaft angeboten, und die Befristung endet beim Speichern.

Mehr dazu: `qconnect help configuration`.

---
title: Ein Target hinzufügen
keywords: [Target hinzufügen, Menü, Baukasten, Schritt für Schritt, Liste des Providers, Auswahl, Ausschluss, Haken, Ebene, Suche]
---
# Ein Target hinzufügen

{new} in der Liste der Targets öffnet ein Menü, wenn es etwas anzubieten gibt. Hat der Provider nichts anzubieten, öffnet es stattdessen eine leere Textzeile.

## Das Menü

Ein **Target** ist ein Teil eines Services, etwa ein Ordner. Tippen filtert das Menü. {enter} wählt die markierte Zeile oder übernimmt, wenn nichts passt, das Getippte als Target. Die Zeilen sind:

- Ein Target, das eine andere Connection zum selben Service nutzt, mit den Namen dieser Connections.
- `neu ...`, `Schritt für Schritt`: baut ein Target Teil für Teil. Jeder Schritt bietet die Werte an, die der Service schon nutzt, und `*` steht für alle. {back} geht einen Schritt zurück.
- `... aus der Liste des Providers wählen`: öffnet die Auswahl unten.
- `Als Ausschluss hinzufügen`: Die Einträge, die du als Nächstes wählst, bleiben außerhalb dessen, was die Targets erreichen. Die Zeile bietet dann an, wieder zurückzuschalten.
- `Target eintippen`: die leere Textzeile. Tippst du eine Web-Adresse des Services, bietet eine Zeile an, nachzusehen, worauf sie zeigt.

{save} übernimmt das Getippte und speichert das Formular. {back} bricht die Eingabe ab.

## Die Auswahl

Die Auswahl liest mit dem Credential der Connection, was der Service hat, und zeigt je eine Ebene als Tabelle mit `NAME`, `ART`, `ID` und `PFAD`. Der Titel nennt die Ebene und wie viele Einträge du angehakt hast.

- {up} und {down} bewegen. Weitere Einträge laden, wenn du den letzten erreichst. {reload} liest neu.
- {space} hakt einen Eintrag an. Bei einem Provider, der nur ein Target nimmt, gibt es keine Haken.
- {right} öffnet den markierten Eintrag zur Ebene darunter, und {left} geht wieder hoch.
- {search} sucht. Wo der Provider selbst sucht, wird er nach einer kurzen Pause gefragt.
- {nextkind} zeigt die nächste Art von Einträgen auf dieser Ebene.
- {enter} übernimmt die angehakten Einträge oder, wenn keiner angehakt ist, den markierten. Der Provider prüft alle, und es wird keiner übernommen, wenn nicht alle stimmen.
- {back} löscht zuerst eine Suche, geht dann eine Ebene hoch und schließt zuletzt die Auswahl. Bei Haken fragt es vorher.

Mehr dazu: `qconnect help configuration`.

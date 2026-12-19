---
title: Filter und gezeigte Zeit
keywords: [Filter, Modus, Tag, Zeitraum, alle, Datum, Kalender, Weg, Client, Tool, Connection, Effect, Ergebnis]
---
# Filter und gezeigte Zeit

Filter bestimmen, welche Zeilen des Protokolls du siehst. Sie löschen nichts.

## Die Filter

- `Modus`: `Tag` zeigt einen Tag, `Zeitraum` mehrere Tage hintereinander, `Alle` alles, was noch da ist.
- `Datum` oder `Zeitraum`: welche Tage. Bei `Alle` gibt es das Feld nicht.
- `Weg`: wie ein Aufruf kam, etwa `CLI` für die Befehlszeile oder `MCP` für das Programm eines Agents.
- `Client`, `Tool`, `Conn` und `Erg.`: das Programm des Agents, die Aktion, die Connection und das Ergebnis.
- `Effect`: die Art der Aktion, etwa `read` (lesen) oder `delete` (löschen).

Mehrere Filter gelten zusammen: Es bleibt nur, was zu allen passt. `alle` schaltet einen Filter ab.

## Wählen

- {filter} geht zu den Filtern. Ist das Fenster schmal, öffnen sie sich als eigene Liste.
- {left} und {right} ändern den markierten Filter, {enter} öffnet seine Werte zur Auswahl. {next} geht zum nächsten Filter.
- In der eigenen Liste übernimmt {enter} deine Wahl, {back} verwirft sie. Über der Tabelle gilt eine Änderung sofort.

## Tage wählen

{enter} auf `Datum` oder `Zeitraum` öffnet ein Formular mit Kalender.

- Tippe ein Datum wie `2027-03-31`, oder drücke {enter} auf dem Feld und wähle einen Tag. {pageup} und {pagedown} blättern zu einem anderen Monat, {home} geht zu heute.
- Für einen Zeitraum füllst du `von` und `bis` aus. `von` darf nicht nach `bis` liegen.
- {save} übernimmt die Tage. {back} lässt die alten.

Tage zählen in der Zeitzone deines Computers. Tage, die älter sind als die Aufbewahrung des Protokolls, sind leer.

Mehr dazu: `qconnect help keys`.

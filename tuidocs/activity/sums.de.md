---
title: Summen und Tage auf einen Blick
keywords: [Zusammenfassung, MCP-Sitzungen, Tokens, Größe, Bytes, Raster, Reiter Aktivität, Reiter Details, P50, P95]
---
# Summen und Tage auf einen Blick

Neben den Zeilen hat das Protokoll drei Ansichten, die sie zusammenzählen. Alle zählen nur die Aufrufe, die deine Filter und deine Suche übrig lassen.

## Die Zusammenfassung

{summary} zeigt je Tool, wie oft es lief und wie groß seine Antworten waren. Ein Agent, ein KI-Programm, das für dich arbeitet, muss jede Antwort lesen, und große kosten Zeit und Geld.

- `AUFRUFE`: wie oft das Tool lief.
- `~TOK`: die geschätzte Größe aller Antworten zusammen in **Tokens**, den Textstücken, in denen ein KI-Programm zählt und abrechnet. `MAX` ist die größte einzelne Antwort.
- `P50`: Die Hälfte der Antworten war höchstens so groß. `P95`: 95 von 100 waren es.
- `OHNE GRÖßE`: Aufrufe, deren Größe nicht erfasst wurde.

## MCP-Sitzungen

{sessions} zählt zusammen, was jeder Agent von seinem Start bis zu seinem Ende mit diesem Programm ausgetauscht hat. **MCP** ist der Weg, über den Programme von Agents Tools aufrufen. Nur Aufrufe, die so kamen, erscheinen. Die Zahlen sind geschätzt und enthalten nicht, was der Agent selbst denkt oder schreibt.

In beiden Ansichten geht {back} zurück zu den Zeilen.

## Der Reiter Aktivität

Er zeigt ein Feld je Tag: je dunkler, desto mehr Aufrufe. Die Zeile darüber zählt die Aufrufe, den Anteil, der geklappt hat, und die Fehler.

- `×`: vor der Zeit, die aufbewahrt wird, über den Tag ist also nichts bekannt.
- `✗`: An dem Tag gibt es Einträge, die nachträglich geändert wurden.
- `⚠`: Eine Zeile des Tages ließ sich nicht lesen, ein Vermerk schließt sie ab.
- `…`: An dem Tag fehlen Einträge.

Der Reiter `Tabelle` zeigt wieder die Zeilen. Der Reiter `Details` enthält die Zusammenfassung und die Sitzungen.

Mehr dazu: `qconnect help keys`.

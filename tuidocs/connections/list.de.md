---
title: Connections-Liste
keywords: [Connections, Liste, leer, neu, Test, klonen, umbenennen, löschen, Filter, Gruppe, Status]
---
# Connections-Liste

Diese Liste zeigt jede **Connection**, den Weg eines Agents zu einem Service. Die Zeilen sind nach Provider gruppiert und zeigen `NAME`, `STATUS`, `SERVICE`, `EFFECTS`, `TOOLS` und `BESCHREIBUNG`. Ein **Effect** ist, was ein Tool mit Daten tut, etwa lesen oder anlegen. Die Leiste über den Zeilen stellt `Gruppe`, `Status` und `Sortierung` ein und enthält die Suche.

## Tasten

- {enter} oder {edit} öffnet das Formular der markierten Connection. Auf einer Gruppenzeile klappt {enter} die Gruppe ein.
- {next} wechselt, wo das Terminal breit genug ist, in die Seitenleiste rechts, siehe die Seite zur Seitenleiste neben einer Liste.
- {new} legt eine Connection an. {clone} beginnt eine Kopie der markierten.
- {rename} öffnet das Formular beim Namen. {delete} fragt vorher, siehe Löschen unter Dialoge und Listen.
- {test} testet die markierte Connection, siehe die Seite zum Test.
- {search} filtert die Liste. {setup} startet die geführte Einrichtung.

## Wenn die Liste leer ist

Die Liste sagt, dass eine Connection einen Service und ein Credential braucht. Fehlt eines davon, lehnt {new} ab und sagt dir, was fehlt. Lege sie in der Bibliothek an oder drücke {setup}, das beide auf dem Weg anlegt. Gibt es beide, öffnet {new} das Formular einer neuen Connection. Hast du schon Connections, fragt es zuerst, ob du leer beginnst oder von einer davon aus.

## Die Hinweiszeile

Enthält der Tresor Umbenennungen, die die Konfiguration nicht kennt, erscheint unten eine Hinweiszeile. {down} von der letzten Zeile erreicht sie, und {enter} öffnet die Liste dieser Umbenennungen, siehe die Seite zu gefundenen Umbenennungen.

Mehr dazu: `qconnect help configuration`.

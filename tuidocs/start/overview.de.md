---
title: Kacheln, Hinweise und letzte Aufrufe
keywords: [Übersicht, Kacheln, nächste Schritte, letzte Aktivität, Raster, leer, nicht eingerichtet, Update verfügbar]
---
# Kacheln, Hinweise und letzte Aufrufe

Diese Seite erklärt, was die Übersicht zeigt. Ein **Agent** ist ein KI-Programm, das für dich arbeitet. Du kannst von hier nur nachsehen und weiterspringen, geändert wird nichts. {down} geht zur ersten Kachel, {enter} öffnet den Bereich, der zur markierten gehört.

## Die Kacheln

- `Connections`, `Services` und `Credentials` zählen deine Einträge, `Tokens` die Schlüssel, mit denen ein Agent Änderungen selbst freigeben darf.
- `Anfragen` zählt, worum Agents gebeten haben und worüber du noch nicht entschieden hast.
- `Freigaben` zählt Connections, die keine Secrets bekommen, bis du sie freigibst.
- `braucht verschlüsselten Tresor`: Das gibt es erst, wenn der Tresor, die geschützte Ablage für deine Secrets, eine Passphrase hat. Fehlt sie einem Tresor aus einer früheren Version, gibt er bis dahin auch keine Secrets heraus.
- `Tresor gesperrt` oder `Passphrase hier nötig`: Die Zahl lässt sich noch nicht lesen. {enter} auf der Kachel öffnet die Liste, dort kannst du die Passphrase eingeben.

## Nächste Schritte

Das Programm nennt, was fehlt oder wartet: den Tresor einrichten, eine erste Connection einrichten, eine testen, über eine Anfrage entscheiden, eine Connection freigeben, eine Passphrase setzen, eine alte `credentials.yaml` in den Tresor übernehmen. {enter} öffnet die Stelle. Du darfst jeden Schritt offen lassen.

## Letzte Aktivität

Die letzten Aufrufe mit Zeit, Tool, Connection und Ergebnis. Ein **Aufruf** ist eine einzelne Aktion, die ein Agent oder du über eine Connection ausgeführt hat. Ein Haken heißt, dass es geklappt hat, ein Kreuz, dass nicht. Das ganze Protokoll steht im Bereich Aktivität.

Wo Platz ist, zeigt ein Raster daneben ein Feld je Tag. Je dunkler, desto mehr Aufrufe an diesem Tag.

## Noch nichts da

Nach einer frischen Installation steht in den Kacheln 0, der Tresor ist `nicht eingerichtet`, und es sind keine Aufrufe protokolliert. Das ist kein Fehler. Der erste nächste Schritt, `Tresor einrichten`, wählt die Passphrase. {setup} führt dich Schritt für Schritt zur ersten Connection.

Gibt es eine neuere Version des Programms, zeigt die Kopfzeile `Update` mit der laufenden und der neueren Version. {update} fragt, ob sie installiert werden soll.

Mehr dazu: `qconnect help start`.

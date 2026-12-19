---
title: Aktivität, das Protokoll aller Aufrufe
keywords: [Aktivität, Protokoll, Aufrufe, Agent, Tabelle, Status, Ergebnis, geprüft, ungeprüft, beschädigt, verändert, leer, Suche]
---
# Aktivität, das Protokoll aller Aufrufe

Hier siehst du, was deine Agents, die KI-Programme, die für dich arbeiten, und du selbst über deine Connections getan habt. Jede Aktion ist eine Zeile, auch Änderungen an einer Connection. Das Protokoll enthält nie, was gesendet oder empfangen wurde, und kein Secret. Ändern oder löschen kannst du hier nichts.

Zuerst siehst du heute. `Keine Einträge` heißt oft nur, dass heute nichts geschah: Wähle mit {filter} eine andere Zeit.

## Die Spalten

- `STATUS` sagt, ob dem Eintrag zu trauen ist, siehe unten.
- `WEG`: `CLI` ist die Befehlszeile, `MCP` der Weg, den Programme von Agents nutzen.
- `CLIENT`: das Programm des Agents, wo es seinen Namen nannte.
- `TOOL` und `CONNECTION`: welche Aktion lief und über welche Connection.
- `ERGEBNIS`: `ok` oder ein kurzer Name des Fehlers, etwa `timeout`.
- `ANTW.` und `DAUER`: die Größe der Antwort und wie lange es dauerte.

## Der Status

- `✓ geprüft`: Der Eintrag ist unverändert.
- `? ungeprüft`: Das Programm kann ihn nicht prüfen, weil der Tresor, die geschützte Ablage für deine Secrets, gesperrt oder nicht verschlüsselt ist oder es beim Schreiben war. Das ist üblich und kein Alarm.
- `✗ verändert`: Der Eintrag oder einer daneben passt nicht. Die Datei wurde später geändert, oder eine Zeile mittendrin lässt sich nicht lesen. Kannst du es nicht erklären, sieh deine Connections und Freigaben durch.
- `⚠ beschädigt`: Eine Zeile der Datei lässt sich nicht lesen, meist weil ein Absturz oder eine volle Platte sie beim Schreiben abgeschnitten hat. Der nächste Eintrag hat sie mit einem Vermerk abgeschlossen, das Protokoll läuft von dort weiter. Der Rest der Kette ist intakt.
- `… Lücke`: Es fehlen Einträge, die da sein müssten.

## Tasten

- {enter} öffnet den markierten Eintrag. {search} durchsucht die Zeilen, {back} löscht die Suche.
- {filter} engt die Zeilen ein, siehe die Seite zu Filtern.
- {summary} und {sessions} zeigen, wie viele Daten die Aufrufe brauchten, siehe die Seite zu Summen.
- {next} wechselt zwischen den Reitern `Tabelle`, `Aktivität` und `Details`, den Filtern und den Zeilen.

Wie viele Tage bleiben, ist eine Tresor-Einstellung, üblich sind 90.

Mehr dazu: `qconnect help keys`.

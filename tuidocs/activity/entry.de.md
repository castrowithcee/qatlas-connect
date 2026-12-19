---
title: Ein Eintrag des Protokolls
keywords: [Protokolleintrag, Detail, Status, Nummer, Anfrage, Antwort, Effect, Ergebnis, Dauer, Aufbewahrungsschnitt]
---
# Ein Eintrag des Protokolls

Alles, was das Protokoll über eine Aktion weiß. Was gefragt und geantwortet wurde, wird nie gespeichert und lässt sich deshalb auch nicht zeigen.

- `Status`: ob der Eintrag unverändert ist, mit dem Grund in Klammern. `ungeprüft` ist üblich ohne verschlüsselten Tresor, die geschützte Ablage für deine Secrets. `verändert` heißt, dass die Datei nach dem Schreiben geändert wurde oder sich eine Zeile mittendrin nicht lesen lässt, ohne dass ein Vermerk sie abschließt.
- `UTC-Datei` und `Nummer`: die Datei des Tages nach Weltzeit und die Nummer des Eintrags.
- `Weg` und `Client`: wie der Aufruf kam und von welchem Programm eines Agents.
- `Tool` und `Connection`: was lief und über welche Connection.
- `Effect`: die Art der Aktion, etwa `read` (lesen) oder `delete` (löschen).
- `Ergebnis`: `success`, also Erfolg, oder der kurze Name des Fehlers. `policy-denied` heißt, dass dieses Programm den Aufruf abgelehnt hat, weil deine Einstellungen ihn nicht erlauben.
- `Dauer`: wie lange es dauerte. `Anfrage` und `Antwort`: die Größen, wo sie erfasst wurden.

Ein Eintrag `Beschädigte Zeile abgeschlossen` ist ebenfalls kein Aufruf. Er hält fest, dass sich die Zeile davor nicht lesen lässt, etwa weil ein Absturz sie abgeschnitten hat. Die Zeile davor trägt den Status `beschädigt`.

Ein Eintrag `Aufbewahrungsschnitt` ist kein Aufruf. Er sagt, dass ältere Tage absichtlich gelöscht wurden, wie es die Tresor-Einstellungen verlangen.

## Tasten

- {back} geht zurück zu den Zeilen.
- {up} und {down} scrollen, {search} durchsucht den Text.
- {copy} kopiert den Text, etwa um jemanden um Hilfe zu bitten. Er enthält Namen deiner Connections, aber kein Secret.
- Die übrigen Schaltflächen unten schalten lange Zeilen und Zeilennummern um.

Kommt dir ein Aufruf fremd vor, suche weitere derselben Connection: Geh zurück und wähle sie mit {filter}. Um sie zu stoppen, stelle die Connection in ihrem Formular auf deaktiviert, im Bereich Connections.

Mehr dazu: `qconnect help keys`.

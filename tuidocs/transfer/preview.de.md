---
title: Import, Vorschau und Ergebnis
keywords: [Import, Vorschau, anlegen, ersetzen, überspringen, Secrets, Schlüsselbund, Ergebnis, zurückgezogen, offen, Warnung]
---
# Import, Vorschau und Ergebnis

## Die Vorschau

Sie listet, was der Import tun würde. Geschrieben wird noch nichts.

- `create`, `replace` und `skip` sagen je Eintrag, ob er neu ist (create), deinen ersetzt (replace) oder ausgelassen wird (skip).
- `ändert Connections dieser Installation`: Connections von dir, die einen ersetzten Service oder ein ersetztes Credential nutzen und danach anders arbeiten würden.
- `bringt lokalen Zugriff aus der Datei mit`: Die Connection darf Ordner auf diesem Computer lesen oder beschreiben oder gespeicherte Anmeldungen weitergeben.
- `ohne`: ein Credential, das hier kein Secret hat, bis du eines eingibst.
- `Secret` und `Warnung` sagen, welche Secrets die Datei mitbringt, wohin sie gehen und ob sie lesbar darin stehen. Sie gehen in den **System-Schlüsselbund** (`Keyring`), den Passwortspeicher deines Computers, oder in den **Tresor**, die geschützte Ablage dieses Programms.
- `Secrets gehen in` nennt beide Orte, den gewählten in eckigen Klammern. {space} oder ein Klick ändert ihn nur für diesen Import. Ein Ort mit `nicht verfügbar` ist nicht wählbar.

- {save} schreibt alles auf einmal. Schlägt etwas fehl, bleibt nichts Halbes zurück.
- {back} geht einen Schritt zurück. Nichts wird geändert.

Geh zurück, wenn du eine Connection nicht kennst oder den lokalen Zugriff, den sie mitbringt.

## Das Ergebnis

Es sagt, wie viele Einträge angelegt, ersetzt und übersprungen wurden. Achte auf diese Zeilen:

- `weiter`: Credentials, deren Secret du noch eingeben musst, im Bereich Bibliothek.
- `zurückgezogen`: Connections, die ihre Freigabe verloren haben, weil ihr Secret ersetzt wurde.
- `offen`: Connections, die kein Secret aus dem Tresor bekommen, bis du sie freigibst, im Bereich Zugriff.
- `Warnung`: was nicht geklappt hat, mit dem Grund.

{enter}, {save} oder {back} geht weiter zu einer Frage, falls eine folgt, oder schließt den Import.

Mehr dazu: `qconnect help configuration`.

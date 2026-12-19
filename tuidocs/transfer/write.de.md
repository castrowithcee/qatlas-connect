---
title: Export, Datei, Vorschau und Ergebnis
keywords: [Export, Datei, Name, Ordner, Vorschau, schreiben, kopieren, Ergebnis, Warnung, fehlt]
---
# Export, Datei, Vorschau und Ergebnis

## Die Datei

Tippe einen Namen für die Datei, wenn du willst mit Ordner, etwa `~/connections.yaml`. `~` steht für deinen persönlichen Ordner. Beim Tippen erscheinen passende Ordner: {up} und {down} markieren einen, {next} übernimmt ihn.

- {save} oder {enter} geht weiter zur Vorschau.
- {back} geht einen Schritt zurück. Nichts wird geschrieben.

Eine vorhandene Datei wird nie ersetzt. Wähle dann einen anderen Namen. Die neue Datei kann nur dein Benutzerkonto lesen, solange du sie nicht woandershin kopierst oder verschiebst.

## Die Vorschau

Sie nennt die Datei und was mitkommt. Bei einem Service oder Credential, das du nicht selbst angehakt hast, nennt sie die Connection, die es braucht. Secrets werden genannt, nie gezeigt. Achte auf eine Zeile `Warnung`: Sie sagt dir, wenn Secrets lesbar in der Datei stünden.

- {save} schreibt die Datei oder gibt den Text an die Zwischenablage.
- {back} geht einen Schritt zurück. Bis jetzt ist nichts geschrieben.

Geh zurück, wenn dort ein Eintrag steht, den die andere Person oder der andere Computer nicht kennen soll.

## Das Ergebnis

Der letzte Bildschirm sagt, was geschrieben wurde. `fehlt` nennt ein verlangtes Secret, das hier nicht gespeichert ist. `ohne` nennt Credentials, deren Secret du auf dem anderen Computer eingeben musst.

Füge den Text nach dem Kopieren bald in den Import des anderen Fensters ein. Das Terminal sagt nicht, ob das Kopieren geklappt hat. Kommt der Text abgeschnitten an, lehnt der Import ihn ab. Exportiere dann in eine Datei.

{enter} oder {back} schließt den Export.

Mehr dazu: `qconnect help configuration`.

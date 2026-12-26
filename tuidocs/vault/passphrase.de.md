---
title: Passphrase festlegen oder ändern
keywords: [Passphrase, festlegen, ändern, bestätigen, verschlüsseln, neue Passphrase, aktuelle Passphrase, vergessen, erstes Secret, Passphrase fehlt]
---
# Passphrase festlegen oder ändern

**Eine vergessene Passphrase ersetzt du nur mit dem Wiederherstellungsschlüssel.** Drücke {next}, wo das Programm nach ihr fragt. Ohne beide beginnst du mit einem leeren Tresor neu und trägst jedes Secret noch einmal ein. Schreib die Passphrase an einem sicheren Ort auf, bevor du weitermachst. Mehrere Wörter ohne Zusammenhang merkst du dir leichter als Zeichen, und sie sind schwerer zu erraten als ein Wort.

## Das erste Secret

`Passphrase für den Tresor festlegen?` kommt, wenn das erste Secret in den Tresor soll. Ohne Passphrase gibt es keinen Tresor.

- Eine Passphrase und {enter}, dann dieselbe noch einmal: Der Tresor wird verschlüsselt und das Secret gespeichert. Danach siehst du einmal den Wiederherstellungsschlüssel.
- {enter} bei leerer Zeile: Die Eingabe wird abgelehnt und nichts wird gespeichert.
- {back}: Nichts wird gespeichert.

## Wenn einem älteren Tresor die Passphrase fehlt

Ein Tresor aus einer früheren Version kann noch ohne Passphrase sein. Er gibt dann keine Secrets heraus und speichert keine, und Aufrufe, die eines brauchen, schlagen fehl. Deshalb kommt `Passphrase für den Tresor festlegen` gleich beim Start und immer, wenn etwas ein Secret im Tresor speichern oder entfernen soll.

- Eine neue Passphrase und {enter}, dann dieselbe noch einmal: Alles im Tresor wird verschlüsselt, kein Secret geht verloren. Dann siehst du einmal den Wiederherstellungsschlüssel, und nach deiner Antwort läuft weiter, was du begonnen hast.
- {back}: Alles bleibt, wie es ist. Du kannst dich weiter umsehen und die Passphrase später setzen.

Die Connections, die jetzt daraus lesen, werden dabei freigegeben. Eine Connection mit einem zusätzlichen Zertifikat wird nur freigegeben, wenn das Gerät in deinem eigenen Netz steht und zu diesem Zertifikat passt. Sonst bleibt sie offen, und die Meldung sagt, warum und was als Nächstes zu tun ist. Willst du sie vorher durchsehen, geh mit {back} zurück und öffne den Bereich Connections. Agents können den Tresor danach nutzen, sobald du `qconnect vault unlock` in einem Terminal ausführst. Lesbare Kopien des Tresors in `backups/` werden dabei gelöscht, spätestens beim nächsten Entsperren mit der Passphrase, und die Meldung sagt, wie viele. Eine Kopie anderswo, etwa eine Datensicherung, bleibt lesbar.

Lag neben den lesbaren Secrets noch ein früherer verschlüsselter Tresor, geht er nicht verloren. Die Meldung danach nennt den Ordner, in dem er liegt. Seine frühere Passphrase öffnet ihn weiterhin.

## Ändern

- `Aktuelle Passphrase des Tresors` prüft zuerst die Passphrase, die jetzt gilt.
- `Neue Passphrase des Tresors` fragt nach der neuen und `Passphrase des Tresors bestätigen` noch einmal nach derselben. Sind beide verschieden, ändert sich nichts und du beginnst wieder mit der ersten.
- {next} bei der aktuellen Passphrase legt mit dem Wiederherstellungsschlüssel eine neue fest, wenn du sie vergessen hast. Ohne diesen Schlüssel führt es zu einem leeren Tresor.
- {back} behält in jedem dieser Schritte die alte Passphrase.

Der Wiederherstellungsschlüssel gilt nach der Änderung weiter. Der Tresor ist dann für Agents gesperrt, bis du ihn mit {lock} entsperrst. Nur wenn `entsperrt lassen` an ist, öffnet er sich wieder von selbst. Alte Kopien in `backups/` werden nach dem nächsten erfolgreichen Umbenennen oder einer Migration gelöscht. Eine alte Kopie des Tresor-Ordners anderswo öffnet sich weiter mit der alten Passphrase. Kennt sie jemand anderes, besorge dir auch neue Schlüssel bei deinen Services.

Mehr dazu: `qconnect help vault`.

---
title: Passphrase festlegen oder ändern
keywords: [Passphrase, festlegen, ändern, bestätigen, verschlüsseln, neue Passphrase, aktuelle Passphrase, vergessen, erstes Secret]
---
# Passphrase festlegen oder ändern

**Eine vergessene Passphrase lässt sich nicht wiederherstellen.** Du müsstest dir jedes Secret im Tresor neu besorgen. Schreib sie an einem sicheren Ort auf, bevor du weitermachst. Mehrere Wörter ohne Zusammenhang merkst du dir leichter als Zeichen, und sie sind schwerer zu erraten als ein Wort.

## Das erste Secret

`Passphrase für den Tresor festlegen?` kommt, wenn das erste Secret in den Tresor soll.

- Eine Passphrase und {enter}, dann dieselbe noch einmal: Der Tresor wird verschlüsselt.
- {enter} bei leerer Zeile: Das Secret liegt in einer Datei ohne Verschlüsselung. Wer deine Dateien lesen kann, kann es lesen. Verschlüsseln kannst du später unter Einstellungen im Reiter Tresor.
- {back}: Nichts wird gespeichert.

## Später verschlüsseln

`Passphrase für den Tresor festlegen` fragt zweimal nach einer neuen Passphrase und verschlüsselt dann alles im Tresor. Die Connections, die jetzt daraus lesen, werden dabei freigegeben, sieh sie also vorher durch. Eine Connection mit einem zusätzlichen Zertifikat wird nur freigegeben, wenn das Gerät in deinem eigenen Netz steht und zu diesem Zertifikat passt. Sonst bleibt sie offen, und die Meldung sagt, warum und was als Nächstes zu tun ist. {back} lässt den Tresor unverschlüsselt. Eine frühere Kopie, etwa eine Datensicherung, bleibt lesbar.

## Ändern

- `Aktuelle Passphrase des Tresors` prüft zuerst die Passphrase, die jetzt gilt. Dieselbe Frage kommt, bevor die Verschlüsselung ausgeschaltet wird.
- `Neue Passphrase des Tresors` fragt nach der neuen und `Passphrase des Tresors bestätigen` noch einmal nach derselben. Sind beide verschieden, ändert sich nichts und du beginnst wieder mit der ersten.
- {back} behält in jedem dieser Schritte die alte Passphrase.

Nach der Änderung ist der Tresor für Agents gesperrt, bis du ihn mit {lock} entsperrst. Nur wenn `entsperrt lassen` an ist, öffnet er sich wieder von selbst. Eine alte Kopie des Tresor-Ordners öffnet sich weiter mit der alten Passphrase. Kennt sie jemand anderes, besorge dir auch neue Schlüssel bei deinen Services.

Mehr dazu: `qconnect help vault`.

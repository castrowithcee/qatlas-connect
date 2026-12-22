---
title: Tresor
keywords: [Tresor, Passphrase, verschlüsseln, sperren, entsperren, Zustand, Secrets, Schutz, Tresor-Prozess]
---
# Tresor

**Eine vergessene Passphrase lässt sich nicht wiederherstellen.** Ohne sie öffnet niemand den Tresor, und du müsstest dir jedes Passwort und jeden Schlüssel darin neu besorgen. Bewahre sie an einem sicheren Ort außerhalb dieses Computers auf.

Der **Tresor** ist ein Ordner neben der Konfiguration, der deine **Secrets** enthält, die Passwörter und Schlüssel deiner Services. Eine **Passphrase**, ein längeres Passwort, verschlüsselt ihn: Ohne sie sind seine Dateien nicht lesbar.

## Der Zustand

- `Noch kein Tresor`: Er entsteht, wenn du das erste Secret darin speicherst.
- `unverschlüsselt`: Es ist keine Passphrase gesetzt. Wer deine Dateien lesen kann, kann die Secrets lesen.
- `verschlüsselt, gesperrt`: Dieses Fenster braucht die Passphrase. Sieh in die Kopfzeile: Bei `Tresor gesperrt` kann auch keine Connection ein Secret lesen. Bei `Tresor entsperrt` funktionieren die Connections, und nur dieses Fenster ist noch zu.
- `verschlüsselt, entsperrt`: Freigegebene Connections können ihre Secrets nutzen. Ein **Tresor-Prozess**, ein Programm im Hintergrund, hält den Tresor für Agents offen, die KI-Programme, die für dich arbeiten, auch wenn du dieses Fenster schließt.

{lock} entsperrt oder sperrt ihn von fast jedem Bildschirm aus.

## Die Aktionen

{enter} auf einer Zeile startet sie. Welche Zeilen es gibt, hängt vom Zustand ab.

- `Verschlüsseln`: setzt eine Passphrase.
- `Passphrase ändern`: fragt nach der aktuellen und dann nach einer neuen.
- `Verschlüsselung aus`: legt jedes Secret lesbar ab. Fragt vorher nach.
- `credentials.yaml migrieren`: holt Secrets aus der lesbaren Datei einer früheren Version. Die Zeile gibt es nur, wenn eine solche Datei da ist. Aus dieser Datei wird kein Secret gelesen. Solange sie Einträge hat, nennt die Übersicht diesen Schritt.

Die Zeilen darunter sind die Einstellungen, erklärt auf der nächsten Seite.

## Wovor er nicht schützt

Ein entsperrter Tresor verhindert, dass Secrets versehentlich gelesen werden. Er hält kein Programm auf, das unter deinem Benutzerkonto läuft und es gezielt auf sie abgesehen hat.

Mehr dazu: `qconnect help vault`.

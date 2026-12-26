---
title: Tresor
keywords: [Tresor, Passphrase, Wiederherstellungsschlüssel, verschlüsseln, sperren, entsperren, Zustand, Secrets, Schutz, Tresor-Prozess]
---
# Tresor

**Eine vergessene Passphrase ersetzt du nur mit dem Wiederherstellungsschlüssel.** Den siehst du einmal, sobald der Tresor eine Passphrase bekommt. Ohne beide öffnet niemand den Tresor. Du beginnst dann mit einem leeren neu und trägst jedes Passwort und jeden Schlüssel noch einmal ein. Bewahre beide an einem sicheren Ort außerhalb dieses Geräts auf.

Der **Tresor** ist ein Ordner neben der Konfiguration, der deine **Secrets** enthält, die Passwörter und Schlüssel deiner Services. Eine **Passphrase**, ein längeres Passwort, verschlüsselt ihn: Ohne sie sind seine Dateien nicht lesbar.

## Der Zustand

- `Noch kein Tresor`: Richte ihn mit dem ersten nächsten Schritt der Übersicht ein. Sonst entsteht er, wenn du das erste Secret darin speicherst.
- `Passphrase fehlt`: Der Tresor stammt aus einer früheren Version. Er gibt keine Secrets heraus und speichert keine, bis du eine Passphrase setzt. Alle Secrets darin bleiben erhalten, aber bis dahin kann sie jeder lesen, der an deine Dateien kommt.
- `verschlüsselt, gesperrt`: Dieses Fenster braucht die Passphrase. Sieh in die Kopfzeile: Bei `Tresor gesperrt` kann auch keine Connection ein Secret lesen. Bei `Tresor entsperrt` funktionieren die Connections, und nur dieses Fenster ist noch zu.
- `verschlüsselt, entsperrt`: Freigegebene Connections können ihre Secrets nutzen. Ein **Tresor-Prozess**, ein Programm im Hintergrund, hält den Tresor für Agents offen, die KI-Programme, die für dich arbeiten, auch wenn du dieses Fenster schließt.

{lock} entsperrt oder sperrt ihn von fast jedem Bildschirm aus. Fehlt die Passphrase, fragt {lock} nach einer neuen.

## Die Aktionen

{enter} auf einer Zeile startet sie. Welche Zeilen es gibt, hängt vom Zustand ab.

- `Verschlüsseln`: setzt die fehlende Passphrase und behält alle Secrets.
- `Passphrase ändern`: fragt nach der aktuellen und dann nach einer neuen.
- `Schlüssel anlegen`, `Schlüssel ersetzen`, `Schlüssel entfernen`: verwalten den Wiederherstellungsschlüssel für eine vergessene Passphrase. Die Zeile darüber zeigt, ob es einen gibt.
- `neu beginnen`: beginnt mit einem leeren Tresor, wenn Passphrase und Wiederherstellungsschlüssel beide verloren sind. Das geht auch bei gesperrtem Tresor, fragt erst nach und behält den alten Tresor.
- `credentials.yaml migrieren`: holt Secrets aus der lesbaren Datei einer früheren Version. Die Zeile gibt es nur, wenn eine solche Datei da ist. Aus dieser Datei wird kein Secret gelesen. Solange sie Einträge hat, nennt die Übersicht diesen Schritt.

Die Zeilen darunter sind die Einstellungen, erklärt auf der nächsten Seite.

## Wovor er nicht schützt

Ein entsperrter Tresor verhindert, dass Secrets versehentlich gelesen werden. Er hält kein Programm auf, das unter deinem Benutzerkonto läuft und es gezielt auf sie abgesehen hat.

Mehr dazu: `qconnect help vault`.

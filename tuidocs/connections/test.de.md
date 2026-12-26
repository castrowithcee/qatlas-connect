---
title: Test einer Connection
keywords: [Test, Verbindungstest, Ergebnis, ok, fehlgeschlagen, prüfen, Credential, Einrichtungsanleitung]
---
# Test einer Connection

Ein Test prüft, ob eine **Connection** funktioniert: ob der Service antwortet und das **Credential**, die eingerichtete Anmeldung, annimmt. Er sendet mit diesem Credential eine kleine, harmlose Anfrage an den Service. An deiner Konfiguration ändert sich nichts.

## Starten

- In der Connections-Liste testet {test} die markierte Connection.
- Nachdem die geführte Einrichtung eine Connection gespeichert hat, testet {test} die neue.

Während er läuft, bricht {back} ihn ab, und nichts wird gemeldet. Ein Test, der nicht laufen kann, sagt warum, etwa wenn ein Secret fehlt oder der Tresor gesperrt ist. Die Meldung nennt, was du als Nächstes öffnen und tun sollst.

## Das Ergebnis

Das Ergebnis öffnet sich als Meldung unter dem Namen der Connection.

- `[ok]` sagt, dass der Service die Connection angenommen hat.
- `[fehlgeschlagen]` nennt eine Klasse des Fehlers und erklärt sie in einfachen Worten, etwa dass der Server nicht geantwortet hat, dass er das Credential abgelehnt hat oder dass die sichere Verbindung scheiterte. Nutzt der Provider mehrere Server, kann die Erklärung jeden fehlgeschlagenen mit Grund nennen, immer auf Englisch. Bei manchen Fehlern ergänzt die Meldung den Link zur Einrichtungsanleitung des Providers, die sagt, was der Token des Providers braucht.

{enter} oder {back} schließt die Meldung. Andere Tasten wirken erst, wenn die Meldung geschlossen ist.

## Wenn ein Test fehlschlägt

- Die sichere Verbindung scheitert am Zertifikat eines Geräts in deinem privaten Netz: Die TUI fragt „Ist das dein eigenes Gerät?“, und nach einem Ja läuft der Test erneut.
- Die Connection wartet auf Freigabe und ihr Service hat ein Zertifikat: Der Test sieht sich trotzdem das Zertifikat des Geräts an und fragt oder sagt, was damit nicht stimmt. Ein Ja gibt eine nie freigegebene Connection nicht frei, die Meldung nennt dann den zweiten Schritt: Zugriff, dann Freigaben.
- Server antwortet nicht oder sichere Verbindung scheitert: prüfe die `Basis-URL` des Services und dein Netz.
- Der Service lehnt das Credential ab oder verweigert: prüfe die Secrets des Credentials und die Rechte des Tokens.
- Ein Secret fehlt: öffne Credentials, bearbeite das Credential und trage das Secret dort ein.

Mehr dazu: `qconnect help configuration`.

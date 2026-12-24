---
title: Schritt 6, Zusammenfassung
keywords: [Zusammenfassung, speichern, Test, Verbindungstest, gespeichert, prüfen]
---
# Schritt 6, Zusammenfassung

Dieser Schritt zeigt, was die Einrichtung schreiben wird. Bevor du hier speicherst, wird nichts geschrieben.

- Jede Zeile nennt eine Entscheidung: den Provider, den Service, das Credential, die Connection, ihre Targets, etwaige Ausschlüsse (Teile, die nicht erreichbar sein sollen), ihre Beschreibung und ihren Zugriff. Ein Service oder Credential ist als `neu` oder `vorhanden, unverändert` gekennzeichnet.
- Ein Service mit Serveradressen nennt jede mit Bezeichnung, Server, Port und Verschlüsselung.
- Bei Secrets nennt die Zusammenfassung, wohin jedes kommt. Einen Wert zeigt sie nie.
- Wo der Bildschirm Platz hat, verweist ein Link auf die Anleitung des Providers, die sagt, welche Rechte sein Token braucht.

## Tasten

- {save} speichert zuerst die neuen Secrets und dann die Konfiguration. Hat dein Tresor eine Passphrase, wirst du vielleicht zuerst danach gefragt. Schlägt das Speichern fehl, bleibt alles stehen, was du getippt hast, und du kannst erneut speichern oder zurückgehen.
- {back} geht zurück zu Schritt 5. Auf einem breiten Terminal zeigt links eine Schrittliste, wo du bist.

## Nach dem Speichern

Der Bildschirm sagt dann, dass die Connection gespeichert ist.

- {test} testet die Connection. Es sendet mit dem Credential eine kleine, harmlose Anfrage an den Service. Das Ergebnis öffnet sich als Meldung.
- {back} öffnet die Connections-Liste mit der neuen Connection als Auswahl. Läuft ein Test, bricht {back} ihn ab.

Mehr dazu: `qconnect help configuration`.

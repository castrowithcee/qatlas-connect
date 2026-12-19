---
title: Zertifikate eines Service
keywords: [Zertifikat, Zertifikate, vertrauen, https, eigenes Gerät, einfügen, Datei, entfernen, Aussteller, SHA-256]
---
# Zertifikate eines Service

Ein **Zertifikat** ist der Nachweis, mit dem sich ein Gerät ausweist, wenn du seine Adresse über https öffnest. Dein Betriebssystem kennt die Zertifikate der üblichen Websites. Ein Gerät zu Hause, etwa ein NAS, nutzt oft eines, das es selbst ausgestellt hat. Dein System kennt es nicht, deshalb wird die Verbindung abgelehnt.

Dieser Dialog fügt einem Service ein solches Zertifikat hinzu. Es gilt dann nur für die Adresse dieses Service, für keine andere.

## Eintragen

- Füge den Text des Zertifikats ein. Er beginnt mit `BEGIN CERTIFICATE`.
- Oder gib den Pfad einer Datei an, die es enthält. {enter} setzt es.
- {back} bricht ab und ändert nichts.

Angenommen werden nur Zertifikate. Alles andere wird abgelehnt, und die Meldung wiederholt nicht, was du eingegeben hast.

## Danach

Das Formular zeigt, wie viele Zertifikate gesetzt sind. {info} auf der Zeile zeigt Aussteller, Ablaufdatum und SHA-256-Fingerabdruck jedes Zertifikats. {delete} auf der Zeile entfernt sie. Erst mit {save} im Formular gilt etwas.

Liest eine Connection dieses Service ihr Secret aus dem verschlüsselten Tresor, fragt das Speichern einmal, ob du dem Zertifikat vertraust, siehe die Seite zum Vertrauen in ein Zertifikat.

Bei einem eigenen Gerät musst du selten etwas von Hand eintragen. Scheitert der Test einer Connection am Zertifikat eines Geräts in deinem privaten Netz, fragt die TUI selbst „Ist das dein eigenes Gerät?“.

Mehr dazu: `qconnect help configuration`.

---
title: Bibliothek
keywords: [Bibliothek, Services, Credentials, Reiter, Secrets, Bereiche]
---
# Bibliothek

Die Bibliothek enthält die Bausteine einer Connection, in zwei Reitern: Services und Credentials. Ein **Service** ist das Programm, das du erreichst, etwa eine Nextcloud auf deinem eigenen NAS. Ein **Credential** ist, wie du dich dort anmeldest, und es sagt, wo die Secrets liegen. Eine **Connection** verbindet je eines davon. Mehrere Connections können sich einen Service oder ein Credential teilen, ein Secret wird also nur einmal gespeichert.

## Zurechtfinden

- {area} öffnet einen Bereich über die Ziffer, die zu seinem Platz in der Reiterzeile gehört. Die Reiterzeile ist die Zeile mit den Bereichen ganz oben. Die Ziffer der Bibliothek öffnet sie bei Services.
- Auf der Leiste über der Liste wechseln {left} und {right} zwischen den Reitern, und {down} geht in die Liste.
- {prev} bringt dich von einer Liste zurück zur Leiste.

## Was du hier tust

- Einen Service oder ein Credential auf seinem Reiter anlegen, ändern, umbenennen oder löschen.
- Prüfen, welche Connections einen Eintrag nutzen: Das zeigt die Seitenleiste neben der Liste als Zahl.

Du musst die Bausteine nicht von Hand bauen. {setup} legt auf dem Weg zu einer neuen Connection einen Service und ein Credential an.

Geschrieben wird erst, wenn du das Formular speicherst, in dem du die Änderung gemacht hast. Secret-Werte kommen nie in die Konfigurationsdatei. Sie gehen in den Schlüsselbund, den Tresor oder die Umgebungsvariable, die du gewählt hast.

Mehr dazu: `qconnect help configuration`.

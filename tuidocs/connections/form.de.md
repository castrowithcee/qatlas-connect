---
title: Formular einer Connection
keywords: [Connection-Formular, Abschnitte, Name, Zustand, Aktiv für, Service, Credential, Targets, Tools, Zugriff, Erweitert, speichern]
---
# Formular einer Connection

Dieses Formular bearbeitet eine Connection. Eine **Connection** verbindet einen **Service**, das Programm, das du erreichst, mit einem **Credential**, also damit, wie du dich dort anmeldest, und legt fest, was ein **Agent**, ein KI-Programm, das für dich arbeitet, tun darf. Die Liste der Abschnitte links zeigt, wo du bist.

## Bewegen und speichern

- {next} geht zur nächsten Zeile, {enter} auf einer Textzeile auch. {pageup} und {pagedown} springen zwischen den Abschnitten.
- {save} speichert das ganze Formular. {back} verlässt es und fragt vorher nach, wenn es ungespeicherte Änderungen gibt.
- {info} erklärt die Zeile, auf der du stehst. {keys} listet die Aktionen des Formulars.

## Die Abschnitte

- Allgemein: `Provider` bestimmt, welche Services und Credentials du wählen kannst. `Name` ist der Schlüssel, den Agents nutzen. `ID` ist schreibgeschützt. `Beschreibung` ist eine optionale Zeile, die Agents sehen, sie darf also kein Secret und keine persönlichen Daten enthalten. `Zustand` ist `aktiv` oder `deaktiviert`, und eine deaktivierte Connection bedient und listet nichts. `Aktiv für` begrenzt, wie lange die Connection aktiv bleibt. Zur Wahl stehen unbegrenzt, feste Zeiten von 10 Minuten bis 24 Stunden oder eine eigene Dauer wie `7d` für sieben Tage. Danach lehnt sie ab wie eine deaktivierte.
- Service und Credential: wähle aus denen, die du hast.
- Targets: `Targets` und `Pfade`, siehe die Seiten zu Targets und Pfaden.
- Tools: `Profil` und `Tools`, siehe die Seite zu den Tools.
- Zugriff: `Zugriff`, `Effects` und `Blockiert`, siehe die Seite zu den Tools, und `Auf Zeit`, siehe die Seite über Tools auf Zeit.
- Erweitert: `Uploads` und `Downloads` nennen lokale Verzeichnisse, deren Dateien die Tools lesen oder schreiben dürfen, und `Weitergabe` listet die Payload-Secrets, die ihre Tools weitergeben dürfen. Er bleibt zu, solange er nichts enthält.

## Einen geänderten Namen speichern

Ein neuer Name wird nicht sofort gespeichert. Zuerst listet ein Probelauf alles auf, was die Umbenennung berührt, siehe die Seite zum Umbenennen. Hat dein Tresor eine Passphrase, fragt das Speichern danach.

Mehr dazu: `qconnect help configuration`.

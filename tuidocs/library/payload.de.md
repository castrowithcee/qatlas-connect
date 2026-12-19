---
title: Payload-Secrets
keywords: [Payload-Secret, Weitergabe, Felder, Login, weitergegeben, maskiert, freigeben]
---
# Payload-Secrets

Ein **Payload-Secret** ist ein Bündel benannter Werte, etwa Benutzername und Passwort eines Online-Shops. Ein Tool kann die Werte an eine andere Website weitergeben, etwa um sich dort anzumelden. Der Agent nennt dafür nur den Namen des Bündels, die Werte tippt niemand erneut. Für die Anmeldung einer Connection dient dagegen ein Credential.

Zu diesem Formular kommst du mit {new} auf der Credentials-Liste, indem du `Payload-Secret` wählst.

## Das Formular

- `Name`: ein frei gewählter Kurzname ohne Leerzeichen.
- `ID`: schreibgeschützt, beim ersten Speichern vergeben.
- `Secrets`: `System-Schlüsselbund` oder `Tresor`, nie Umgebungsvariablen. Bei einem gespeicherten Eintrag kannst du es nicht ändern. Um die Werte zu verlegen, lösche das Payload-Secret und lege es neu an.
- `Beschreibung`: eine optionale Zeile, etwa `Login meines Online-Shops`. Agents sehen sie, trage also nie ein Secret oder persönliche Daten ein.
- Eine maskierte Zeile für jedes Feld. Der Wert wird nie gezeigt und hat mindestens 4 Zeichen. Bei einem gespeicherten Feld behält eine leere Zeile den gespeicherten Wert.
- `Neues Feld`: tippe einen Feldnamen, etwa `username`, und drücke {enter}. Die Zeile für seinen Wert erscheint darüber.

{removefield} auf einer Wertzeile entfernt das Feld nach einer Rückfrage. Sein gespeicherter Wert wird beim Speichern gelöscht.

{save} speichert die Werte und den Eintrag zusammen. {back} verlässt das Formular und fragt vorher nach, wenn du etwas getippt hast.

## Weitergabe

Ein Payload-Secret wird erst genutzt, wenn eine Connection es erlaubt. Hake es dafür im Formular der Connection in der Zeile `Weitergabe` an. Ohne Haken geben ihre Tools keines weiter.

Mehr dazu: `qconnect help configuration`.

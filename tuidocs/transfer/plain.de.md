---
title: Secrets unverschlüsselt schreiben?
keywords: [Klartext, unverschlüsselt, Secrets, Warnung, lesbar, löschen]
---
# Secrets unverschlüsselt schreiben?

**Nach einem Ja enthält die Datei deine Passwörter und Schlüssel lesbar.** Wer die Datei lesen kann, kann sie benutzen: andere Programme auf diesem Computer, jeder, dem du sie schickst, und wer sie in einer Datensicherung oder einem synchronisierten Ordner findet.

- {yes} macht mit einer unverschlüsselten Datei weiter. Geschrieben ist noch nichts: Es folgen der Name der Datei und die Vorschau.
- {no} oder {back} geht zurück zur Wahl davor. Nichts wird geschrieben.

## Wann du Nein sagst

Fast immer. Der verschlüsselte Weg nimmt dieselben Secrets mit und kostet dich nur eine Export-Passphrase, ein Passwort für diese eine Datei. Wähle {no} und dann `mit Secrets, verschlüsselt mit einer Export-Passphrase`.

Ja ist nur sinnvoll, wenn die Datei nie einen Ort verlässt, dem du vertraust, und du sie sofort löschst.

## Wenn du es trotzdem tust

1. Schreibe sie in einen Ordner, der nicht synchronisiert und nicht gesichert wird.
2. Bring sie auf einem Weg hinüber, den andere nicht lesen können, nicht per Mail oder Chat.
3. Lösche sie gleich nach dem Import, auf beiden Computern. Der Import fragt danach, löscht aber nur die Datei, die er gelesen hat.

Ist die Datei doch in falsche Hände geraten, besorge dir neue Passwörter und Schlüssel bei deinen Services. Löschen hilft dann nicht mehr.

Mehr dazu: `qconnect help configuration`.

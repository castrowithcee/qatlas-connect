---
title: Mit leerem Tresor neu beginnen
keywords: [neu beginnen, leerer Tresor, Passphrase verloren, Wiederherstellungsschlüssel verloren, beides verloren, alter Tresor, Ordner, unterbrochen]
---
# Mit leerem Tresor neu beginnen

**Das ist für den Fall, dass Passphrase und Wiederherstellungsschlüssel beide verloren sind.** Hast du den Wiederherstellungsschlüssel noch, nimm ihn: Er legt eine neue Passphrase fest, und du verlierst nichts. {next} in der Frage bringt dich dorthin, wenn der Tresor einen solchen Schlüssel hat.

Hierher kommst du mit {next} aus jeder Frage nach der Passphrase des Tresors oder mit der Zeile `neu beginnen` im Bereich Einstellungen unter Tresor. Eine Passphrase brauchst du dafür nicht.

## Was du verlierst und was du behältst

- **Verloren:** alle Passwörter und Schlüssel im Tresor, die Freigaben deiner Connections, die Tokens von Agents und die Tresor-Einstellungen.
- **Behalten:** deine Services und Connections und Secrets im Keyring, der Passwortablage deines Betriebssystems.
- **Beiseitegelegt:** Der alte Tresor kommt in einen eigenen Ordner und bleibt verschlüsselt. Findest du seine Passphrase wieder, öffnet sie den Ordner. Sonst kann ihn niemand lesen.

## Die Schritte

1. {yes} geht weiter. {no}, {enter} und {back} brechen ab, und nichts ändert sich.
2. Wähle eine neue Passphrase und gib sie zweimal ein. {back} bricht auch hier noch ab.
3. Eine Meldung nennt den Ordner des alten Tresors und die Credentials, denen jetzt das Secret fehlt. Schreib dir den Ordner auf.
4. Gibt es in `backups/` lesbare Kopien eines früheren Tresors, nennt diese Meldung sie zuerst, und die nächste fragt noch einmal nach. Dort löscht {enter} sie. Darin stehen vielleicht noch Secrets, die du verloren hast. Willst du etwas behalten, lass die Meldung offen und kopiere die Dateien vorher an einen anderen Ort.
5. Du siehst einmal den Wiederherstellungsschlüssel des neuen Tresors. Schreib ihn auf und bewahre ihn außerhalb dieses Geräts auf.

**Jede Eingabe der neuen Passphrase löscht diese Kopien**, auch in einem anderen Fenster oder Terminal und auch, wenn du das Programm bei dieser Meldung beendet hast. Sichere also, was du brauchst, bevor du die Passphrase irgendwo eingibst.

Was du vor der Frage begonnen hattest, läuft nicht weiter. Hast du etwas in ein Formular eingegeben, bleibt es offen, und du speicherst es noch einmal. Nur ungespeicherte Änderungen an den Tresor-Einstellungen entfallen.

## Damit wieder alles läuft

1. Trag jedes fehlende Secret im Bereich Bibliothek unter Credentials ein. Oder importiere einen verschlüsselten Export, wenn du einen hast: im Bereich Einstellungen unter Übertragung.
2. Gib jede Connection im Bereich Zugriff unter Freigaben frei. Bis dahin funktioniert sie nicht.
3. Lege neue Tokens für deine Agents an, wenn sie welche hatten.

Ein Passwort, das du nicht mehr hast, musst du beim Dienst neu ausstellen.

## Wenn es unterbrochen wurde

Endete das Programm mittendrin, etwa bei einem Stromausfall, öffnet keine Passphrase den Tresor. Verloren ist nichts. Die Frage `Neubeginn zu Ende führen?` kommt dann von selbst, sobald das Programm die Passphrase braucht, und auch, wenn du das erste Secret eines neuen Tresors speicherst. {yes} führt ihn zu Ende, und ein solches Secret wird gleich danach gespeichert. Der Wiederherstellungsschlüssel des alten Tresors hilft hier nicht.

Hat es nicht geklappt, sagt die Meldung, warum, und der alte Tresor ist noch da.

In einem Terminal macht `qconnect vault start-over` dasselbe. Ein Agent kann es nicht.

Mehr dazu: `qconnect help vault`.

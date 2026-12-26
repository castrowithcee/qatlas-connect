---
title: Wiederherstellungsschlüssel aufbewahren
keywords: [Wiederherstellungsschlüssel, Passphrase vergessen, aufschreiben, aufbewahren, neue Passphrase]
---
# Wiederherstellungsschlüssel aufbewahren

**Du siehst den Schlüssel nur dieses eine Mal.** Schreib ihn auf, bevor du antwortest. Das Programm speichert ihn nirgends und zeigt ihn nie wieder.

Der **Wiederherstellungsschlüssel** ist eine lange Folge aus Buchstaben und Ziffern, die mit `AGE-SECRET-KEY-` beginnt. Er kommt, sobald dein Tresor eine Passphrase hat. Er ist wie ein Zweitschlüssel, den du bei jemandem hinterlegst: Im Alltag brauchst du ihn nicht. Hast du deine Passphrase vergessen, legst du mit ihm eine neue fest, und alles im Tresor bleibt erhalten.

## Wo du ihn aufbewahrst

- **Außerhalb dieses Geräts**, etwa auf Papier bei deinen Unterlagen oder in einem Passwortmanager auf deinem Telefon. Geht das Gerät verloren, geht er sonst mit verloren.
- **Nicht bei einer Kopie des Tresors.** Wer den Schlüssel und die Dateien des Tresors hat, kann alles darin lesen.
- Groß- und Kleinschreibung ist egal. Der Bindestrich gehört dazu.

## Deine Antworten

- {yes}: Du hast ihn aufgeschrieben. Danach geht es dort weiter, wo du warst.
- Drückst du {yes}, während der Schlüssel gerade erst erscheint, passiert noch nichts. Warte einen Moment und drücke die Taste noch einmal.
- Keine andere Taste schließt die Ansicht, und sie schließt sich nie von selbst. Bei {forcequit} fragt das Programm erst nach.

## Wenn etwas schiefgeht

- Steht dort, dass es noch keinen Schlüssel gibt, ist der Tresor trotzdem in Ordnung. {enter} geht weiter. Lege den Schlüssel später in einem Terminal mit `qconnect vault recovery-key create` an.
- Hast du ihn nicht aufgeschrieben oder verloren, legt derselbe Befehl einen neuen an, solange du die Passphrase noch weißt. Der frühere öffnet dann nichts mehr.
- Passphrase vergessen? `qconnect vault passphrase --recovery-key` fragt in einem Terminal nach dem Schlüssel und dann nach einer neuen Passphrase.

Mehr dazu: `qconnect help vault`.

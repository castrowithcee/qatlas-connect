---
title: Der Wiederherstellungsschlüssel
keywords: [Wiederherstellungsschlüssel, Passphrase vergessen, aufschreiben, aufbewahren, anlegen, ersetzen, entfernen, neue Passphrase]
---
# Der Wiederherstellungsschlüssel

**Du siehst einen neuen Schlüssel nur ein einziges Mal.** Schreib ihn auf, bevor du antwortest. Das Programm speichert ihn nirgends und zeigt ihn nie wieder.

Der **Wiederherstellungsschlüssel** ist eine lange Folge aus Buchstaben und Ziffern, die mit `AGE-SECRET-KEY-` beginnt. Er kommt, sobald dein Tresor eine Passphrase hat. Er ist wie ein Zweitschlüssel, den du bei jemandem hinterlegst: Im Alltag brauchst du ihn nicht. Hast du deine Passphrase vergessen, legst du mit ihm eine neue fest, und alles im Tresor bleibt erhalten.

## Wo du ihn aufbewahrst

- **Außerhalb dieses Geräts**, etwa auf Papier bei deinen Unterlagen oder in einem Passwortmanager auf deinem Telefon. Geht das Gerät verloren, geht er sonst mit verloren.
- **Nicht bei einer Kopie des Tresors.** Wer den Schlüssel und die Dateien des Tresors hat, kann alles darin lesen.
- Groß- und Kleinschreibung ist egal. Der Bindestrich gehört dazu.

## Deine Antworten

- {yes}: Du hast ihn aufgeschrieben. Danach geht es dort weiter, wo du warst.
- Drückst du {yes}, während der Schlüssel gerade erst erscheint, passiert noch nichts. Warte einen Moment und drücke die Taste noch einmal.
- Keine andere Taste schließt die Ansicht, und sie schließt sich nie von selbst. Bei {forcequit} fragt das Programm erst nach.

## Anlegen, ersetzen, entfernen

Der Bereich Einstellungen zeigt unter Tresor, ob es einen Schlüssel gibt. Jede Aktion fragt zuerst nach der aktuellen Passphrase, und {back} ändert dort nichts.

- `Schlüssel anlegen`: legt den ersten an und zeigt ihn einmal.
- `Schlüssel ersetzen`: legt einen neuen an, etwa wenn du den bisherigen verloren hast oder ihn jemand gesehen hat. Der bisherige öffnet dann nichts mehr.
- `Schlüssel entfernen`: nimmt ihn weg. Vergisst du danach deine Passphrase, verlierst du alles im Tresor und beginnst mit einem leeren neu.

Ließ sich kein neuer Schlüssel anlegen, ist der Tresor trotzdem in Ordnung. {enter} geht weiter, und du kannst es dort noch einmal versuchen. In einem Terminal machen `qconnect vault recovery-key create` und `qconnect vault recovery-key remove` dasselbe.

Passphrase vergessen? Drücke {next}, wo das Programm nach ihr fragt. Auch diesen Schlüssel verloren? Drücke dort noch einmal {next}, dann beginnst du mit einem leeren Tresor neu.

Mehr dazu: `qconnect help vault`.

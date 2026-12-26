---
title: Passphrase vergessen
keywords: [Passphrase vergessen, vergessen, Wiederherstellungsschlüssel, neue Passphrase, zurücksetzen, falscher Schlüssel]
---
# Passphrase vergessen

**Mit deinem Wiederherstellungsschlüssel legst du eine neue Passphrase fest, und alles im Tresor bleibt erhalten.** Du hast ihn aufgeschrieben, als der Tresor seine Passphrase bekam, oder später in den Tresor-Einstellungen. Er beginnt mit `AGE-SECRET-KEY-`.

Hierher kommst du mit {next} aus jeder Frage nach der Passphrase des Tresors. Hat der Tresor keinen Wiederherstellungsschlüssel, fragt {next} dort stattdessen, ob du mit einem leeren Tresor neu beginnen willst.

**Auch den Schlüssel verloren?** Drücke noch einmal {next}. Dann beginnst du mit einem leeren Tresor neu, und der alte bleibt erhalten.

## Die Schritte

1. Tippe den Wiederherstellungsschlüssel oder füge ihn ein. Angezeigt wird davon nichts. Groß- und Kleinschreibung ist egal, und Leerzeichen zählen nicht.
2. Wähle eine neue Passphrase und gib sie zweimal ein.
3. Die Meldung `Die neue Passphrase ist festgelegt` sagt dir, dass es geklappt hat. Die alte Passphrase öffnet nichts mehr.

Danach steht wieder die Frage da, von der du gekommen bist. Gib dort die neue Passphrase ein, dann läuft weiter, was du begonnen hast. Der Wiederherstellungsschlüssel legt nur die Passphrase fest. Er entsperrt den Tresor nicht und bestätigt keine Änderung.

{back} führt bei jedem Schritt zur Frage zurück. Die Passphrase bleibt dann, wie sie ist.

## Was sich sonst ändert

- Der Wiederherstellungsschlüssel gilt weiter. Behalte ihn.
- War der Tresor für Agents offen, die KI-Programme, die für dich arbeiten, wird er vor der Änderung gesperrt, auch wenn sich der Schlüssel als falsch herausstellt. Eine Meldung sagt es dir am Ende. {lock} entsperrt ihn wieder.

## Wenn es nicht klappt

- `Falscher Schlüssel`: Nichts hat sich geändert, und du kannst es beliebig oft versuchen. Vergleiche den Schlüssel Zeichen für Zeichen mit deiner Notiz. Hast du später einen neueren angelegt, gilt nur der.
- `Der Tresor hat keinen Wiederherstellungsschlüssel mehr`: Er wurde inzwischen in einem anderen Fenster oder einem Terminal entfernt. Jetzt öffnet nur noch die Passphrase den Tresor. Ohne sie beginnst du mit einem leeren neu.

In einem Terminal macht `qconnect vault passphrase --recovery-key` dasselbe.

Mehr dazu: `qconnect help vault`.

---
title: Tresor entsperren und sperren
keywords: [entsperren, sperren, Passphrase, Admin-Sitzung, Agents, falsche Passphrase]
---
# Tresor entsperren und sperren

{lock} stellt eine von zwei Fragen, je nachdem, ob der Tresor gesperrt oder offen ist.

## Tresor entsperren

Tippe die Passphrase des Tresors. Angezeigt wird davon nichts.

- {enter} entsperrt den Tresor. Ab dann können Agents jede Connection nutzen, die du freigegeben hast, ohne dich zu fragen, bis der Tresor wieder gesperrt ist. Außerdem beginnt die **Admin-Sitzung**: Eine Zeit lang kannst du in diesem Fenster ändern, ohne die Passphrase erneut einzugeben.
- {back} bricht ab. Der Tresor bleibt gesperrt.

Eine falsche Passphrase ändert nichts, und du kannst sie erneut tippen. Du kannst es beliebig oft versuchen. Hast du sie vergessen, legst du mit {next} und deinem Wiederherstellungsschlüssel eine neue fest. Ohne diesen Schlüssel führt {next} zu einem leeren Tresor: Du trägst deine Secrets neu ein, und der alte Tresor bleibt erhalten.

Brich ab, wenn du dich nur umsehen willst oder nichts änderst, was ein Secret braucht. Die meisten Bildschirme gehen auch bei gesperrtem Tresor.

Der Tresor sperrt sich selbst nach den Zeiten in den Tresor-Einstellungen, üblich nach 12 Stunden ohne Nutzung, und beim Neustart des Computers. Ist `entsperrt lassen` an, bleibt er stattdessen offen.

## Tresor jetzt sperren?

- {yes} sperrt den Tresor für dieses Fenster, für jedes andere Fenster und für alle Agents. Aufrufe, die ein Secret daraus brauchen, schlagen fehl, bis jemand die Passphrase wieder eingibt. Auch wenn `entsperrt lassen` an ist, bleibt er dann gesperrt, selbst nach einem Neustart.
- {no} oder {back} lässt ihn entsperrt.

Sperre ihn, wenn Agents in deiner Abwesenheit nicht arbeiten sollen oder wenn dir etwas verdächtig vorkommt. Beim Sperren geht nichts verloren. Wähle {no}, wenn ein Agent mitten in einer Aufgabe ist, die er beenden soll.

Mehr dazu: `qconnect help vault`.

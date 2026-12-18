---
title: Löschen
keywords: [löschen, entfernen, Frage, bestätigen]
---
# Löschen

Diese Frage kommt, bevor ein Eintrag einer Liste entfernt wird, etwa ein Service, ein Credential oder eine Connection. Sie nennt den Eintrag und sagt, was mit ihm geschieht.

- {yes} entfernt den Eintrag.
- {no} oder {back} behält ihn.
- {enter} gibt die markierte Antwort, und das ist immer die, die ihn behält.

Entfernt wird der Eintrag nur aus der Konfiguration. Bei einem Credential, dessen Secrets im Schlüsselbund oder im Tresor liegen, sagt die Frage, dass die gespeicherten Secrets bleiben, wo sie sind. Entferne sie vorher mit {delete} auf der Zeile des Secrets im Credential oder später mit `qconnect credential delete`.

Ein Klick außerhalb der Frage tut nichts, ein versehentlicher Klick löscht also nie.

Mehr dazu: `qconnect help keys`.

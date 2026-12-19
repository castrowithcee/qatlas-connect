---
title: Verschlüsselung ausschalten
keywords: [Verschlüsselung ausschalten, entschlüsseln, unverschlüsselt, lesbar, Freigaben, Agent-Tokens]
---
# Verschlüsselung ausschalten

**Nach einem Ja liegt jedes Secret im Tresor lesbar auf der Platte.** Wer die Dateien dieses Computers lesen kann oder eine Kopie davon bekommt, etwa eine Datensicherung, kann dann deine Passwörter und Schlüssel lesen.

Diese Frage kommt, nachdem du die aktuelle Passphrase eingegeben hast.

- {yes} schaltet die Verschlüsselung aus. Die Passphrase wird für nichts mehr gebraucht.
- {no} oder {back} lässt den Tresor verschlüsselt. {enter} tut dasselbe, weil diese Antwort die markierte ist.

## Was mit einem Ja noch wegfällt

- **Freigaben:** Jede Connection kann ihre Secrets lesen, auch eine geänderte. Ein Agent, der die Konfigurationsdatei bearbeitet, wird nicht mehr aufgehalten.
- **Agent-Tokens:** Alle werden gelöscht. Mit einem Token kann ein Agent Änderungen in Grenzen selbst freigeben.
- **Die Tresor-Einstellungen:** Zeiten und Protokoll-Aufbewahrung stehen wieder auf den üblichen Werten.
- **Die Frage vor einer Änderung:** Das Programm fragt nicht mehr nach einer Passphrase.

## Rückgängig machen

Du kannst jederzeit mit einer neuen Passphrase wieder verschlüsseln. Die alten Tokens und Einstellungen kommen nicht zurück, und Kopien aus der Zeit, in der die Secrets lesbar waren, bleiben lesbar.

Wähle {no}, wenn du nur seltener gefragt werden willst. Stelle dafür in den Tresor-Einstellungen `Admin-Leerlauf` oder `Leerlaufzeit` länger. Willst du nicht nach jedem Neustart entsperren, ist `entsperrt lassen` der kleinere Schritt: Die Dateien bleiben verschlüsselt.

Mehr dazu: `qconnect help vault`.

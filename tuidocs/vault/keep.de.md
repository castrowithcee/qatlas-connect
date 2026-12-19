---
title: Tresor entsperrt lassen
keywords: [entsperrt lassen, Maschinenschlüssel, Neustart, ohne Passphrase, Warnung, Server]
---
# Tresor entsperrt lassen

**Nach einem Ja liegt der Schlüssel zum Tresor auf diesem Computer.** Jedes Programm, das unter deinem Benutzerkonto läuft, kann den Tresor damit öffnen. Das kann auch, wer die ganze Platte kopiert oder ein Gerät mitnimmt, dessen Platte nicht verschlüsselt ist.

Die Frage kommt, wenn du die Tresor-Einstellungen mit eingeschaltetem `entsperrt lassen` speicherst.

- {yes} speichert die Einstellung und legt einen **Maschinenschlüssel** ab, eine Datei, die den Tresor anstelle der Passphrase öffnet. Nach einem Neustart öffnet der erste Aufruf den Tresor von selbst. Er sperrt sich nicht mehr nach Zeit: Leerlaufzeit und maximale Entsperrdauer gelten nicht.
- {no} oder {back} speichert nichts, auch keine anderen geänderten Zeilen. {enter} tut dasselbe. Das Formular bleibt, wie du es verlassen hast.

## Was bleibt

- Änderungen brauchen weiter die Passphrase: Speichern, Freigeben, Tokens und Einstellungen. Der Maschinenschlüssel genügt dafür nie.
- {lock} sperrt den Tresor weiterhin und löscht den Maschinenschlüssel. Er bleibt dann gesperrt, bis du die Passphrase eingibst, auch nach einem Neustart. Das Entsperren legt einen neuen Schlüssel an.

Wer den Maschinenschlüssel vor dem Sperren kopiert hat, kann den Tresor damit öffnen, bis du ihn das nächste Mal mit der Passphrase entsperrst. Um jede Kopie sofort auszuschließen, schalte `entsperrt lassen` aus und speichere.

## Wann du Nein wählst

Sag Ja bei einem Computer, der ohne dich arbeiten muss, etwa einem Server zu Hause, oder bei einem mit verschlüsselter Platte. Wähle {no} bei einem Laptop ohne verschlüsselte Platte, bei einem Computer, den andere unter deinem Konto nutzen, und immer dann, wenn dich die Passphrase nach einem Neustart nicht stört.

Mehr dazu: `qconnect help vault settings`.

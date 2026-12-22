---
title: Export, was mitkommt und mit welchen Secrets
keywords: [Export, auswählen, anhaken, alle, Secrets, Modus, verschlüsselt, age, Klartext, Zwischenablage, nicht möglich]
---
# Export, was mitkommt und mit welchen Secrets

**Ein Export mit Secrets ist immer verschlüsselt.** Ohne die Export-Passphrase kann sie niemand lesen.

## Was mitnehmen

- {space} hakt die markierte Zeile an, auf `alle` sämtliche. Eine Connection bringt ihren Service und ihre Credentials von selbst mit.
- `Standardwerte, die eine exportierte Connection nennen` und `Provider-Notizen` sind Zugaben, die du nur brauchst, wenn du sie nutzt.
- {search} engt die Liste ein. {save} oder {enter} geht weiter. {back} verlässt den Export und fragt vorher nach, sobald etwas angehakt ist.

## Mit oder ohne Secrets

**Secrets** sind die Passwörter und Schlüssel deiner Services.

- `ohne Secrets`: der sicherste Weg. Auf dem anderen Computer gibst du jedes Secret selbst ein.
- `mit Secrets, verschlüsselt mit einer Export-Passphrase`: Du wählst ein Passwort nur für diese Datei. Ohne es kann niemand die Secrets öffnen, auch du nicht.
- Die beiden Wege, die mit `in die Zwischenablage kopieren` beginnen: Es wird keine Datei geschrieben. Den Text fügst du im Import in einem anderen Fenster ein, auch über eine Fernverbindung. Andere Programme können die Zwischenablage lesen, deshalb gehen Secrets auch auf diesem Weg verschlüsselt mit.

`(nicht möglich)` steht hinter Wegen mit Secrets, wenn der Tresor, die geschützte Ablage dafür, keine Passphrase hat oder nicht lesbar ist. Die Zeile darunter sagt, warum. Ist er nur gesperrt, fragt das Programm nach seiner Passphrase, sobald du so einen Weg wählst.

Die Exportdatei mit Secrets ist eine normale **age**-Datei. Brauchst du ein Secret im Klartext, entschlüssele die Datei mit `age -d` und der Export-Passphrase, dafür brauchst du das Programm age. Das Ergebnis enthält jedes Secret lesbar, lösche es also, sobald du fertig bist.

{save} oder {enter} wählt den markierten Weg, {back} geht mit deinen Haken zurück zur Liste.

Mehr dazu: `qconnect help configuration`.

---
title: Zugriff
keywords: [Zugriff, Bereich, Tokens, Freigaben, Anfragen, Agent, Rechte]
---
# Zugriff

Hier entscheidest du, was ein **Agent**, ein KI-Programm, das für dich arbeitet, über das Eingerichtete hinaus mit deinen Connections darf. Der Bereich hat zwei Reiter. {left} und {right} wählen einen auf der Reiterzeile.

- **Freigaben** listet, was auf deine Entscheidung wartet: Anfragen von Agents nach mehr oder weniger Tools oder einer neuen Connection, und Connections, die geändert wurden und ihre Secrets erst nutzen dürfen, wenn du sie freigibst.
- **Tokens** listet die **Agent-Tokens**. Mit einem davon darf ein Agent eine geänderte Connection selbst freigeben, in Grenzen, die du setzt.

## Was ein Agent ohne dich kann

Er kann die eingerichteten und freigegebenen Connections nutzen. Er kann um mehr bitten, und er kann die Konfigurationsdatei bearbeiten, wenn er Zugriff auf deine Dateien hat. Solange der Tresor, die geschützte Ablage für deine Secrets, verschlüsselt ist, bekommt eine geänderte Connection, die daraus liest, kein Secret, bis du oder ein Token sie freigibt. Bei einem unverschlüsselten Tresor oder bei Secrets im System-Schlüsselbund oder in Umgebungsvariablen gibt es diese Prüfung nicht.

## Womit du anfängst

- Die Übersicht sagt, wie viele Anfragen und Freigaben offen sind.
- Bist du bei einem Eintrag nicht sicher, lass ihn offen. Bis zu deiner Entscheidung geschieht nichts. Nur eine Anfrage verfällt, nach 14 Tagen.
- Tokens brauchst du nicht unbedingt. Ohne sie wartet jede Freigabe auf dich, und das ist die vorsichtige Wahl.

Mehr dazu: `qconnect help vault approve`.

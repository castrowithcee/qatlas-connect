---
title: Token anzeigen oder widerrufen
keywords: [Token, Wert, anzeigen, agent.env, widerrufen, löschen, deckt nichts ab, abgelaufen]
---
# Token anzeigen oder widerrufen

**Wer den Wert hat, kann freigeben, was die Vorbilder erlauben, auch jedes Programm, das ihn lesen kann.** Ein Token bewahrt einen Agent vor Fehlern und davor, sich selbst mehr zu nehmen. Er hält kein Programm auf, das ihn gezielt umgehen will.

## Die Seite

- `Status`: `gültig` oder `abgelaufen`.
- `Wert`: verborgen. {reveal} zeigt ihn und verbirgt ihn wieder. Vorher wird vielleicht die Passphrase gefragt. Zeige ihn nur an, wenn niemand sonst deinen Bildschirm sieht.
- `Vorbilder`: die Connections, die seine Grenzen setzen. Eine Warnung nennt eine, die jetzt nichts abdeckt, weil sie umbenannt, gelöscht oder abgeschaltet wurde, abgelaufen oder nicht freigegeben ist oder ihr Credential neu gespeichert oder aus dem Tresor geholt wurde.

## Einem Agent geben

Kopiere den Wert in die Datei `.qatlas/local/connect/agent.env` in dem Ordner, in dem der Agent arbeitet, als Zeile `QCONNECT_AGENT_TOKEN=` und dahinter der Wert. Dieselbe Datei in deinem persönlichen Ordner gilt für alle Ordner. Dieses Programm schreibt den Token nie selbst irgendwohin. Halte die Datei aus allem heraus, was du teilst oder veröffentlichst.

## Agent-Token widerrufen?

{delete} hier oder in der Liste fragt das.

- {yes} macht den Token sofort unbrauchbar, für alle Agents, die ihn haben. Das lässt sich nicht rückgängig machen. Ein neuer Token hat einen neuen Wert.
- {no}, {back} oder {enter} behält ihn.

Was der Agent damit schon freigegeben hat, bleibt freigegeben. Sieh diese Connections im Bereich Connections durch, wenn du ihm nicht mehr traust.

Widerrufe einen Token, den du nicht mehr brauchst oder dessen Wert jemand anderes gesehen haben könnte. Wähle {no}, wenn ein Agent noch damit arbeitet: Seine Freigaben würden wieder auf dich warten. Freigegebene Connections funktionieren weiter.

{back} auf der Seite geht zurück zur Liste.

Mehr dazu: `qconnect help vault token`.

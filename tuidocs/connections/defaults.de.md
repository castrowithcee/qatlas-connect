---
title: Standardwerte
keywords: [Standardwerte, Standard-Connection, Domäne, Provider, Tool, ohne Connection, leer]
---
# Standardwerte

Ein Standardwert sagt, welche **Connection** ein Tool nutzt, wenn niemand eine nennt. Eine Connection ist der Weg, den ein Agent zu einem Service nimmt. Standardwerte sind optional. Ohne einen läuft ein Tool über die einzige Connection, die es anbietet, und fragt nach einem Namen, wenn es mehrere gibt.

Du findest die Standardwerte unter Einstellungen, als eigenen Reiter.

## Die Standard-Ablage für Secrets

Die Zeile über der Liste sagt, wohin die Secrets eines neuen Credentials kommen: in den `Tresor`, die geschützte Ablage für deine Secrets, oder in den `System-Schlüsselbund` dieses Rechners. Was in Klammern steht, gilt. Eine Connection braucht es dafür nicht. Ohne eine Wahl ist es der `Tresor`.

Von der ersten Zeile oder der leeren Liste aus erreicht {up} diese Zeile. {enter}, {left} oder {right} wechselt, ein Klick auch. Ist der System-Schlüsselbund nicht nutzbar, sagt die Zeile das und er lässt sich nicht wählen. Eine gespeicherte Wahl bleibt, bis du sie änderst. Vorhandene Credentials behalten ihre Ablage.

## Die Liste

Jede Zeile paart `PROVIDER ODER TOOL` mit einer `CONNECTION`.

- {enter} oder {edit} öffnet das Formular des markierten Standardwerts.
- {new} legt einen Standardwert an. {delete} fragt vorher, siehe Löschen unter Dialoge und Listen.
- {search} filtert die Liste. {setup} startet die geführte Einrichtung.

## Wenn die Liste leer ist

Die Liste sagt dann, dass es noch keinen Standardwert gibt. {new} öffnet das Formular, sobald es mindestens eine Connection gibt. Vorher sagt die Liste, du sollst zuerst eine Connection anlegen, und {setup} erledigt das.

## Das Formular

- `Domäne`: wofür der Standardwert gilt. Trage die ID eines Providers ein, etwa `nextcloud`, dann gilt der Standardwert für alle seine Tools. Oder trage die ID eines einzelnen Tools ein, etwa `nextcloud.files.files.list`, für genau dieses Tool.
- `Connection`: die Connection, die genutzt wird. Wähle aus den Connections, die du hast.

Passen ein Standardwert für den Provider und einer für das Tool, gewinnt der des Tools. Ein Standardwert, der eine Connection nennt, die die Aufgabe nicht erfüllen kann, wird abgelehnt und nie übersprungen. Beispiel: Ist der Standardwert für `nextcloud` eine Connection nur zum Lesen, wird ein Tool, das Dateien anlegt, darüber abgelehnt, und keine andere Connection springt ein.

{save} speichert. {back} verlässt das Formular und fragt vorher nach, wenn du etwas getippt hast.

Mehr dazu: `qconnect help configuration`.

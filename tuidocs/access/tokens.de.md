---
title: Die Liste der Agent-Tokens
keywords: [Tokens, Agent-Token, Liste, leer, Vorbilder, läuft ab, deckt nichts ab, abgelaufen]
---
# Die Liste der Agent-Tokens

Wird eine Connection, die aus dem verschlüsselten Tresor liest, außerhalb dieses Programms geändert, bekommt sie kein Secret, bis sie freigegeben ist. Meist tust du das selbst unter Freigaben. Ein **Agent-Token** ist ein Schlüssel, mit dem ein Agent, ein KI-Programm, das für dich arbeitet, das selbst darf, in Grenzen, die du setzt.

Damit ein Agent deine Connections nutzt, brauchst du keinen Token. Lege nur einen an, wenn ein Agent Connections ändern soll, ohne jedes Mal auf dich zu warten.

## Die Liste

- `NAME`: dein Name dafür, dahinter eine Warnung, wenn etwas nicht stimmt.
- `LÄUFT AB`: ab wann er nicht mehr funktioniert.
- `MODELS`: die Vorbilder, also die Connections, die seine Grenzen setzen. Ein Token darf nur freigeben, was nicht weiter reicht als eine davon.

Eine Warnung wie `abgelaufen` oder `1 Vorbild deckt nichts ab` heißt, dass der Token oder dieses Vorbild nichts mehr freigibt. Gefährlich ist das nicht, nur warten die Freigaben wieder auf dich. Öffne den Token, um den Grund zu sehen.

## Tasten

- {enter} zeigt einen Token, sein Wert bleibt verborgen.
- {new} legt einen an. {clone} geht vom markierten aus.
- {delete} widerruft ihn nach einer Frage.

## Wenn die Liste leer ist

- Ohne verschlüsselten Tresor gibt es keine Tokens. Setze eine Passphrase unter Einstellungen im Reiter Tresor.
- Ist der Tresor gesperrt oder in diesem Fenster noch nicht offen, fragt {enter} nach der Passphrase.
- Ein Token braucht als Vorbild eine Connection, deren Credential im Tresor liegt. Gibt es keine, sagt die Liste das.

Mehr dazu: `qconnect help vault token`.

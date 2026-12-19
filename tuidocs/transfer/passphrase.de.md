---
title: Die Export-Passphrase
keywords: [Export-Passphrase, bestätigen, verschlüsselt, vergessen, falsche Passphrase, Import]
---
# Die Export-Passphrase

**Ohne sie lassen sich die Secrets in der Datei nicht mehr lesen, auch nicht von dir.** Sie ist ein Passwort für diese eine Datei und hat nichts mit der Passphrase deines Tresors zu tun, der geschützten Ablage für deine Secrets.

## Beim Export

Du wählst sie selbst, und beim Tippen wird nichts davon angezeigt.

- `Export-Passphrase`: Tippe eine neue. {save} oder {enter} geht weiter. Eine leere wird abgelehnt.
- `Export-Passphrase bestätigen`: Tippe dieselbe noch einmal. Sind beide verschieden, beginnst du von vorn.
- {back} geht zurück zur Wahl davor. Nichts wird geschrieben.

Mehrere Wörter ohne Zusammenhang sind leicht zu merken und schwer zu erraten. Nimm nicht die Passphrase deines Tresors: Wer die Datei bekommt und sie errät, könnte sonst auch den Tresor öffnen.

Bring die Passphrase auf einem anderen Weg zum anderen Computer als die Datei. Beides in derselben Nachricht schützt nichts.

## Beim Import

Das Programm fragt, weil die Datei verschlüsselt ist.

- Tippe die Passphrase, die beim Export gewählt wurde. {save} oder {enter} geht weiter zum nächsten Schritt.
- {back} geht zurück. Nichts wird importiert.

Ist sie falsch, sagt das eine Meldung, und nichts hat sich geändert. Du kannst es erneut versuchen. Kennt sie niemand mehr, mach auf dem alten Computer einen neuen Export. Gibt es auch den nicht mehr, musst du dir die Secrets bei deinen Services neu besorgen.

Brich ab, wenn du nicht weißt, woher die Datei kommt.

Mehr dazu: `qconnect help configuration`.

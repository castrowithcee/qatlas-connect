---
title: Tresor-Einstellungen
keywords: [Tresor-Einstellungen, Leerlaufzeit, Maximale Entsperrdauer, Admin-Leerlauf, Protokoll-Aufbewahrung, Update-Verhalten, entsperrt lassen, Proxy, Proxy-Ausnahmen, Proxy der Umgebung, Dauer]
---
# Tresor-Einstellungen

Diese Zeilen der Seite Tresor legen fest, wie lange der Tresor offen bleibt und was bei einem Update geschieht. Sie liegen im Tresor selbst, du kannst sie also nur ändern, solange er verschlüsselt und in diesem Fenster entsperrt ist. Sonst sind sie schreibgeschützt und nennen den Grund. Steht in der Kopfzeile, dass der Tresor entsperrt ist, und sie bleiben es trotzdem, gib mit {enter} auf der Zeile `Passphrase für dieses Fenster` die Passphrase ein. Der Tresor bleibt für deine Agents entsperrt.

Eine Dauer schreibst du als Zahl mit Einheit: `30m` sind 30 Minuten, `12h` sind 12 Stunden.

- `Update-Verhalten`: was ein Update dieses Programms mit einem entsperrten Tresor macht. `handover` übergibt ihn an die neue Version, Agents arbeiten also weiter. `lock` sperrt ihn, und du entsperrst ihn danach wieder. Unter Windows sperrt ein Update immer.
- `Leerlaufzeit`: Der Tresor sperrt sich, wenn so lange kein Secret gelesen wurde. Üblich sind `12h`.
- `Maximale Entsperrdauer`: Der Tresor sperrt sich so lange nach dem Entsperren, ob genutzt oder nicht. `0s` schaltet diese Grenze aus.
- `Admin-Leerlauf`: wie lange du nach Eingabe der Passphrase in diesem Fenster ändern kannst, gezählt ab dem letzten Tastendruck. Üblich sind `10m`. `0` fragt bei jeder Änderung nach der Passphrase.
- `Protokoll-Aufbewahrung`: wie viele Tage des Protokolls aller Aufrufe bleiben. Ältere Tage werden beim nächsten Aufruf endgültig gelöscht.
- `entsperrt lassen`: `an` öffnet den Tresor nach einem Neustart ohne Passphrase. Leerlaufzeit und maximale Entsperrdauer gelten dann nicht. Das Speichern fragt vorher nach, mit einer Warnung.

Unter macOS und Windows gibt es drei weitere Zeilen. Sie gelten ab dem nächsten Aufruf für jede Connection, deren Secret im verschlüsselten Tresor liegt. Eine solche Connection nutzt keinen Proxy, den die Variablen `HTTPS_PROXY` und `HTTP_PROXY` nennen. Braucht dein Netz einen Proxy, trage ihn einmal hier ein.

- `Proxy`: die Adresse deines eigenen Proxys, etwa `http://proxy.example:3128`. Leer heißt kein Proxy. Nur Verbindungen über https nutzen ihn.
- `Proxy-Ausnahmen`: Adressen, die ohne diesen Proxy erreicht werden, mit Komma getrennt, etwa `.intern.example,10.0.0.0/8`.
- `Proxy der Umgebung`: `an` schaltet den Schutz ab, und der Proxy aus den Variablen gilt wieder. Das geht nicht zusammen mit einer eigenen Adresse.

Kürzere Zeiten schützen mehr, fragen dich aber öfter.

## Tasten

- {save} speichert alle Zeilen. Vorher wird vielleicht die Passphrase gefragt.
- In einer Zeile mit Zeit oder Zahl tippst du den neuen Wert. In einer Zeile mit festen Werten öffnet {enter} die Werteliste.
- {back} verlässt die Seite und fragt vorher nach, wenn du etwas geändert hast.

Eine geänderte Leerlaufzeit, maximale Entsperrdauer oder Protokoll-Aufbewahrung erreicht einen offenen Tresor erst, wenn du ihn einmal sperrst und entsperrst. Wer `entsperrt lassen` ausschaltet, sperrt den Tresor damit sofort.

Sagen die Zeilen, dass `settings.age` nicht lesbar ist, dann ist die Datei mit den Einstellungen beschädigt oder stammt von woanders. Bis du eigene Werte speicherst, sperren Updates den Tresor, jede Änderung fragt nach der Passphrase, kein Protokoll wird gelöscht, und unter macOS und Windows wird kein Proxy genutzt.

Mehr dazu: `qconnect help vault settings`.

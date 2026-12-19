---
title: Version wählen, zu einer älteren zurück
keywords: [Versionen, Rollback, ältere Version, Vorabversion, Sicherung, zurückspielen, zurückgehen, neuer]
---
# Version wählen, zu einer älteren zurück

**Zurückgehen hat seinen Preis.** Einer älteren Version fehlt jede Korrektur seitdem, auch bei der Sicherheit. Braucht sie eine ältere Kopie deiner Konfiguration, fehlen die Änderungen an deinen Connections seit damals. Versionen vor `v0.30.0` erreichst du von hier gar nicht.

## Die Liste

- `läuft gerade`: die Version, die du jetzt nutzt. `neuer` und `älter` vergleichen mit ihr.
- `Vorabversion`: eine Vorschau zum Ausprobieren, die noch Fehler haben kann.
- {enter} fragt nach der markierten Version. {back} schließt die Liste.

## Diese Version installieren?

- {yes} lädt und prüft sie. Eine neuere wird wie ein Update installiert. Bei einer älteren probiert das Programm zuerst, ob sie deine Konfiguration lesen kann, und sperrt den **Tresor**, die geschützte Ablage für deine Secrets, sodass du danach die Passphrase eingibst.
- {no} oder {back} ändert nichts.

Sag Nein zu einer älteren Version, außer seit dem letzten Update ist etwas kaputt. Sag Nein zu einer Vorabversion auf einem Computer, auf den du dich verlässt.

## Eine Sicherung zurückspielen?

Kommt nur, wenn die ältere Version deine Konfiguration nicht lesen kann. Die Frage nennt die Sicherung und ihr Datum.

- {yes} spielt diese Sicherung zurück und installiert die Version. Was du seit dem Datum geändert hast, fehlt: Neue Connections sind weg, entfernte Tools werden wieder angeboten. Die heutige Konfiguration wird vorher als Sicherung gespeichert.
- {no} oder {back} ändert gar nichts, und deine jetzige Version bleibt.

Wähle {no}, wenn du seit dem gezeigten Datum viel geändert hast. Sieh nach einem Ja deine Connections durch.

## Zurück zur neueren

Wähle sie hier wieder aus. Hat die ältere Version diese Liste noch nicht, holt `qconnect update` im Terminal die neueste.

Mehr dazu: `qconnect help update`.

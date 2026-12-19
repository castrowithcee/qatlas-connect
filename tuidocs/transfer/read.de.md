---
title: Import, die Datei und der Modus
keywords: [Import, Datei, einfügen, Modus, create, merge, overwrite, vorhandene Einträge, ersetzen]
---
# Import, die Datei und der Modus

Ein Import übernimmt Einträge aus einer Datei, die ein Export geschrieben hat. Importiere nur Dateien, die du selbst gemacht hast oder deren Absender du vertraust: Eine Connection bestimmt, an welche Adresse deine Passwörter gehen und was ein **Agent**, ein KI-Programm, das für dich arbeitet, darf.

## Die Datei

Tippe den Namen der Datei mit Ordner, etwa `~/connections.yaml`. `~` steht für deinen persönlichen Ordner. {next} ergänzt einen Ordner oder Namen.

Oder füge den Text eines kopierten Exports in die Zeile ein. Das Programm erkennt ihn von selbst.

- {save} oder {enter} geht weiter. Ist die Datei verschlüsselt, wird als Nächstes nach ihrer Passphrase gefragt.
- {back} verlässt den Import. Nichts wird geändert.

## Der Modus

Er sagt, was geschieht, wenn es hier schon einen Eintrag mit demselben Namen gibt. Es zählen die Namen, nicht die Inhalte.

- `create` (anlegen): hält an, wenn es auch nur einen Namen schon gibt. Die vorsichtige Wahl für eine frische Installation.
- `merge` (ergänzen): ergänzt nur, was fehlt. Was du hast, bleibt, auch wenn in der Datei etwas anderes steht.
- `overwrite` (überschreiben): ersetzt deinen Eintrag durch den aus der Datei. Deine eigenen Änderungen daran sind verloren. Bringt die Datei ein Secret dafür mit, ersetzt es auch deines.

- {save} oder {enter} zeigt die Vorschau des markierten Modus. Geschrieben wird noch nichts, du darfst also jeden ausprobieren.
- {back} geht einen Schritt zurück.

Wähle `overwrite` nur, wenn die Datei neuer und besser ist als das, was du hast. Mach vorher selbst einen Export, wenn du nicht sicher bist.

Mehr dazu: `qconnect help configuration`.

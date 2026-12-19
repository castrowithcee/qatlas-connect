---
title: Export und Import
keywords: [Übertragung, Export, Import, Sicherung, umziehen, anderer Computer, Datei, kopieren]
---
# Export und Import

Damit nimmst du Connections, Services und Credentials auf einen anderen Computer mit oder bewahrst eine Kopie davon auf. Ein verschlüsselter Tresor, die geschützte Ablage für deine Secrets, fragt vorher nach seiner Passphrase.

- `Export`: {enter} fragt Schritt für Schritt, was mitkommt, ob die **Secrets** mitkommen, also die Passwörter und Schlüssel deiner Services, und wohin geschrieben wird. Geschrieben wird nichts, bevor du am Ende die Vorschau bestätigst.
- `Import`: {enter} fragt nach so einer Datei, zeigt, was sie hier ändern würde, und schreibt erst, nachdem du bestätigt hast.

## Was mitkommt

- Die Services, Credentials und Connections, die du wählst, und alles, was eine Connection braucht.
- Auf Wunsch die Standardwerte, also welche Connection gilt, wenn keine genannt wird, und deine Notizen zu Providern.
- Secrets nur, wenn du sie verlangst, und nur bei verschlüsseltem Tresor. Sonst gibst du sie auf dem anderen Computer neu ein.

Nie dabei sind: welche Connections du freigegeben hast, die Tokens, mit denen Agents Änderungen selbst freigeben, das Protokoll und die Einstellungen des Tresors. Sie bleiben bei diesem Computer.

## Als Sicherung

Ein Export ohne Secrets bringt deine Connections zurück, aber nicht die Passwörter. Für eine vollständige Kopie wähle `mit Secrets, verschlüsselt mit einer Export-Passphrase`. Dieses Passwort für die Datei legst du selbst fest. Bewahre es woanders auf als die Datei.

Behandle jede Exportdatei mit Vorsicht, auch eine ohne Secrets: Sie nennt deine Services, deren Adressen und Ordner.

{back} verlässt diese Seite. Während eines Exports oder Imports geht es einen Schritt zurück.

Mehr dazu: `qconnect help configuration`.

---
title: Über eine Anfrage entscheiden
keywords: [Anfrage, Tools, annehmen, ablehnen, blockieren, Begründung, auf Zeit, Dauer, Effekt ergänzen, Toolliste, Connection anlegen, Tools entfernen]
---
# Über eine Anfrage entscheiden

Ein Agent, ein KI-Programm, das für dich arbeitet, bittet um eine Änderung an deinen Connections. Noch hat sich nichts geändert. Die `Begründung` hat der Agent geschrieben, und niemand hat sie geprüft: Lies sie als Wunsch. Nimm nur an, was zu einer Aufgabe passt, die du ihm gegeben hast.

## Tools ergänzen oder entfernen

Alle Tools sind angehakt. {space} ändert eines oder, auf einer Überschrift, deren Gruppe, {tickall} alle. Eine Antwort gilt für die angehakten Tools. Die übrigen bleiben offen.

- {yes} nimmt an: Die Connection bietet diese Tools dauerhaft oder auf Zeit an, oder sie bietet sie nicht mehr an. Bei einem verschlüsselten Tresor, der geschützten Ablage für deine Secrets, ist die Änderung im selben Schritt freigegeben, wenn die Connection nicht schon vorher offen war. War sie schon offen, etwa weil sich an ihr noch anderes geändert hat, bleibt sie unter Freigaben offen, und die Ansicht und die Meldung danach sagen das.
- {decline} lehnt ab: Nichts ändert sich. Der Agent darf erneut fragen.
- {block} blockiert: Nichts ändert sich, und der Agent darf diese Tools für diese Connection nicht mehr anfragen. Aufheben kannst du das im Formular der Connection. Beim Entfernen von Tools gibt es kein Blockieren.
- {back} entscheidet nichts. Die Anfrage bleibt offen, bis sie verfällt.

Sieh bei Tools genau hin, die löschen, senden oder verwalten.

## Die Frage nach dem Annehmen

{enter} nimmt auf dem markierten Weg an, {back} geht ohne Änderung zurück. Die ersten zwei Wege unten gibt es, wenn die Connection ihre Tools nach **Effekt** anbietet, also nach Arten von Aktionen wie lesen oder löschen.

- `Effekt ergänzen`: erlaubt die ganze Art von Aktion, also meist mehr Tools als angefragt, und auch spätere.
- `Auf Toolliste umstellen`: erlaubt, was heute angeboten wird, dazu die angehakten Tools, und nichts Neues von selbst. Das ist die engere Wahl von beiden.
- `Dauerhaft`: nimmt die angehakten Tools in die Toolliste der Connection auf.
- `Auf Zeit`: Du wählst eine Dauer, etwa zehn Minuten, um eine Seite zu löschen. Die Zeit läuft ab dem Annehmen. Danach sind die Tools von selbst wieder gesperrt, und alles andere bleibt unverändert. Vor dem Annehmen siehst du die Tools und das Ende.
- `Nicht dabei` nennt ein Tool, das eine Gruppe mit Stern wie `wiki.pages.*` nicht abdeckt. Es muss mit seinem eigenen Namen angefragt sein.
- Beim Entfernen steht dort, wie viele Tools bleiben. Ein Tool, das auf Zeit angeboten wird, endet sofort.

## Eine neue Connection

Über sie entscheidest du als Ganzes.

- {yes} öffnet die geführte Einrichtung, vorbelegt mit Name, Targets und Tools. Service und Anmeldung wählst du selbst, du kannst alles ändern, und bis zum Speichern gibt es nichts davon. Brichst du dort ab, bleibt die Anfrage offen.
- {decline} schließt die Anfrage.

Mehr dazu: `qconnect help requests`.

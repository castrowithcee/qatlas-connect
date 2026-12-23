---
title: Die Liste der Freigaben
keywords: [Freigaben, Anfragen, Liste, leer, Art, Änderung, offen, alle freigeben]
---
# Die Liste der Freigaben

Alles, was auf deine Entscheidung wartet, Anfragen von Agents zuerst. Einträge erscheinen von selbst, du kannst keinen hinzufügen.

## Die Spalte ART

- `Anfrage`: Ein Agent bittet um Tools, die eine Connection nicht anbietet. Ein **Tool** ist eine einzelne Aktion, etwa eine Seite lesen.
- `Tools entfernen`: Ein Agent bittet, einer Connection Tools wegzunehmen.
- `Connection anlegen`: Ein Agent bittet um eine neue Connection.
- `Freigabe`: eine Connection, die neu ist oder geändert wurde. Bis du sie freigibst, gibt ihr der Tresor, die geschützte Ablage für deine Secrets, keines, und Aufrufe darüber schlagen fehl. Auch eine Connection, die es schon gab und die zum ersten Mal aus dem Tresor liest, steht hier, selbst wenn du sie gerade gespeichert hast.

Die Spalte ÄNDERUNG sagt, worum es geht: wie viele Tools und wie lange die Anfrage offen bleibt, oder welche Teile der Connection sich geändert haben.

## Tasten

- {enter} öffnet den Eintrag. Entschieden ist damit noch nichts.
- {approve.all} gibt nach einer Frage alle Connections auf einmal frei. Die Frage nennt jede neue Adresse, die ein Secret bekäme, mit ihren Connections und bei einer geänderten Adresse der vorigen. Anfragen gehören nicht dazu. Nutze es nur, wenn du bei jeder Änderung weißt, woher sie kommt.
- {search} engt die Liste ein.

## Wenn Connections fehlen

Freigaben gibt es nur mit einem Tresor, der eine Passphrase hat. Die Liste sagt, warum sie keine zeigen kann:

- Es gibt noch keinen Tresor, oder ihm fehlt die Passphrase: Er gibt keine Secrets heraus, also ist auch nichts freizugeben. Eine fehlende Passphrase setzt du unter Einstellungen im Reiter Tresor. Die Connections, die dann daraus lesen, sind damit freigegeben.
- Der Tresor ist gesperrt oder in diesem Fenster noch nicht offen: {enter} fragt nach der Passphrase. Ist eine Anfrage markiert, öffnet {enter} stattdessen diese.

Anfragen erscheinen in jedem Zustand des Tresors. `Keine offenen Freigaben` heißt, dass nichts zu tun ist.

Eine Zeile unten erscheint, wenn eine Connection oder ein Credential außerhalb dieses Programms umbenannt wurde und der Tresor noch den alten Namen kennt. {down} von der letzten Zeile erreicht sie, {enter} öffnet die Liste, in der du das bereinigst.

Mehr dazu: `qconnect help vault approve`.

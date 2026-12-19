---
title: Fragen nach dem Import
keywords: [Import, freigeben, Datei löschen, Klartext, nicht jetzt, behalten]
---
# Fragen nach dem Import

Der Import ist hier schon geschrieben. Keine der Antworten macht ihn rückgängig.

## Importierte Connections jetzt freigeben?

Kommt bei einem verschlüsselten **Tresor**, der geschützten Ablage für deine Secrets. Er gibt einer Connection ihre Secrets erst, wenn du sie freigegeben hast. Die Connections, um die es geht, stehen darüber.

- {yes} gibt die gezeigten so frei, wie sie importiert wurden. Hat sich an einer noch anderes geändert, bleibt sie offen, und das Ergebnis nennt sie. **Agents**, die KI-Programme, die für dich arbeiten, können sie ab dann nutzen.
- {no} oder {back} gibt keine frei. Sie stehen dann unter Zugriff bei den Freigaben, und du kannst dort jede einzeln ansehen und freigeben.

Sag Nein, wenn die Datei von jemand anderem kommt oder du die Vorschau nicht genau gelesen hast. Einzeln freizugeben dauert etwas länger, aber du siehst dann Adresse, Tools und Ordner jeder Connection.

## Datei löschen?

Kommt, wenn die Datei Secrets lesbar enthielt. Die Frage nennt sie.

- {yes} löscht die Datei. Das lässt sich nicht rückgängig machen, aber ihr Inhalt ist importiert.
- {no} oder {back} behält sie. Dann liegen deine Passwörter und Schlüssel weiter lesbar in dieser Datei.

Ja ist fast immer richtig. Sag nur Nein, wenn du dieselbe Datei gleich noch woanders importieren willst, und lösche sie danach selbst.

Gelöscht wird nur diese eine Datei. Kopien auf dem anderen Computer, auf einem USB-Stick, in Mails oder Datensicherungen bleiben.

Mehr dazu: `qconnect help configuration`.

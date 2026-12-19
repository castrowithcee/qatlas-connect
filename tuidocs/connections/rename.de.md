---
title: Umbenennen
keywords: [umbenennen, Probelauf, Name, Service, Credential, Connection, ID, Verweise, Freigabe, Token]
---
# Umbenennen

Du kannst einen Service, ein Credential und eine Connection umbenennen. Andere Einträge verweisen über den Namen auf sie, deshalb zeigt eine Umbenennung zuerst, was sie berührt, und nichts ändert sich, bis du bestätigst.

## Eine Umbenennung beginnen

- {rename} auf einer Liste öffnet das Formular des markierten Eintrags mit dem Cursor bei `Name`.
- Tippe in einem beliebigen Formular einen neuen `Name` und speichere mit {save}.

Enthält das Formular weitere Änderungen, kommt die Umbenennung zuerst, und sie werden danach unter dem neuen Namen gespeichert. Hat dein Tresor eine Passphrase, fragt die Umbenennung danach.

## Der Probelauf

Eine Frage erscheint, etwa `Connection wiki-main zu wiki-family umbenennen?`, mit dem Hinweis, dass nichts geändert wird, bis du bestätigst. Ihre Zeilen sagen, was eine Umbenennung täte:

- `id`: der Eintrag behält seine ID.
- `Eintrag`: der alte Name wird zum neuen.
- `Ändert`: Stellen, die den Eintrag nennen und dem neuen Namen folgen, etwa die Connections, die einen Service nutzen.
- `Freigabe` oder `Tresor`: wo eine Freigabe oder ein gespeichertes Secret an den Namen gebunden ist und ob sie übertragen werden. Eine Freigabe ist das Okay, das eine Connection braucht, bevor sie aus einem verschlüsselten Tresor lesen darf.
- `Warnung`: etwa ein Agent-Token, der Schlüssel eines Agents, der diesen Eintrag nach der Umbenennung nicht mehr erreicht.
- `Außerhalb`: Stellen, die das Programm nicht ändern kann und unberührt lässt.

Die Zeilen scrollen, wenn sie nicht passen.

## Antworten

- {yes} führt die Umbenennung aus. Danach sagt die Statuszeile, was sich bewegt hat und welche Umgebungsvariablen jetzt unter dem neuen Namen gelesen werden. Das Programm ändert keine Umgebungsvariable.
- {no} oder {back} bricht ab. Nichts wird umbenannt.

Bleibt eine Umbenennung auf halbem Weg stehen, zeigt die Liste der Connections oder der Credentials eine Hinweiszeile, siehe die Seite zu gefundenen Umbenennungen.

Mehr dazu: `qconnect help configuration`.

---
title: Targets
keywords: [Targets, Liste der Targets, Ausschluss, Bezeichnung, entfernen, bearbeiten, erreichbar, ausgeschlossen]
---
# Targets

Ein **Target** ist ein Teil eines Services, auf den eine Connection begrenzt ist, etwa ein Ordner deiner Nextcloud. Ohne Target erreicht die Connection alles, was ihr Credential erreicht. Der Titel nennt, wofür ein Target bei diesem Provider steht, und die Zeile darunter sagt, wie viele du haben darfst.

## Die Liste

Die Liste zeigt jedes `ZIEL` mit seiner `BEZEICHNUNG`. Eine Spalte `STATUS` erscheint, sobald ein Eintrag ausgeschlossen ist.

- {new} fügt ein Target hinzu, siehe die Seite zum Hinzufügen eines Targets. Nimmt der Provider nur eines, lehnt {new} ab, sobald du es hast.
- {enter} oder {edit} bearbeitet das markierte Target als Text. {enter} übernimmt es, {back} bricht die Eingabe ab.
- {rename} gibt dem markierten Target eine Bezeichnung, einen Namen für dich. Leer gelassen, entfernt sie die Bezeichnung. Die geführte Einrichtung hat keine Bezeichnungen.
- {space} schaltet den markierten Eintrag zwischen erreichbar und ausgeschlossen um, wo der Provider Ausschlüsse kennt. Ein ausgeschlossener Eintrag nimmt seinen Teil samt allem darunter aus dem heraus, was die Targets erreichen. Er hat Vorrang vor jedem Target.
- {delete} entfernt das markierte Target nach einer Rückfrage.
- {up} und {down} bewegen.

Ein Target prüft der Provider, wenn du es übernimmst. Ein abgelehntes oder doppeltes Target bleibt mit der Begründung getippt stehen.

## Die Liste behalten

{save} behält die Liste und speichert das ganze Formular. In der geführten Einrichtung geht es stattdessen zum nächsten Schritt. {back} schließt eine unveränderte Liste. Bei Änderungen fragt es vorher, damit nichts stillschweigend verloren geht.

## Die Frage vor dem Entfernen

Die Frage nennt das Target und sagt, dass es die Liste verlässt. {yes} entfernt es. {no}, {back} und {enter} behalten es. Gespeichert wird erst, wenn du das Formular speicherst.

Mehr dazu: `qconnect help configuration`.

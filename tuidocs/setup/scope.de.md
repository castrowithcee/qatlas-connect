---
title: Schritt 4, Umfang
keywords: [Umfang, Name, Targets, Beschreibung, Connection-Name, eingrenzen]
---
# Schritt 4, Umfang

Hier bekommt die Connection ihren Namen und, wenn du willst, eine Begrenzung auf einen Teil des Services.

- `Name`: ein frei gewählter Kurzname ohne Leerzeichen, etwa `nas-files`. Agents wählen die Connection über diesen Namen. Vorbelegt ist der Kurzname des Providers, etwa `nextcloud`, falls noch keine Connection so heißt.
- `Targets`: ein **Target** ist ein Teil eines Services, etwa ein Ordner. Ohne Target erreicht die Connection alles, was das Credential erreicht, und die Zeile sagt `beliebig`. {enter} öffnet die Liste der Targets, wo der Hinweis des Providers sagt, wie ein Target aussieht. Bei einer Nextcloud wird ein Ordner zum Beispiel `folder/Documents` geschrieben.
- `Beschreibung`: eine optionale Zeile dazu, wofür ein Agent die Connection nutzt, etwa `Familienfotos, nur lesen`. Agents sehen sie, trage also nie ein Secret oder persönliche Daten ein.

{save} prüft den Schritt und geht zu Schritt 5. Ein Name, den es schon gibt, wird abgelehnt. {back} geht zu Schritt 3 zurück.

Eine Bezeichnung, also einen eigenen Namen für ein Target, vergibst du erst später, wenn du die gespeicherte Connection bearbeitest.

Mehr dazu: `qconnect help configuration`.

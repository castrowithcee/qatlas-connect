---
title: Schritt 5, Access
keywords: [Zugriff, Profil, Tools, Effects, nach Effect, gewählte Tools, Rechte]
---
# Schritt 5, Access

Hier legst du fest, was ein Agent über die Connection tun darf. Ein **Tool** ist eine einzelne Aktion des Services, etwa Dateien auflisten. Ein **Effect** ist, was ein Tool mit Daten tut: lesen, anlegen, ändern, löschen oder ausführen.

- `Profil`: eine benannte Start-Auswahl von Tools. Die Einrichtung beginnt mit dem Profil, das der Provider empfiehlt, seine Tools sind schon angehakt. Ein Profil ist nur eine Vorauswahl. Gespeichert werden die Haken, und sie schränken nicht ein, was das Credential selbst beim Provider darf.
- `Tools`: wie viele Tools angehakt sind, etwa `19 von 68`. {enter} öffnet die Liste der Tools, um mehr oder weniger anzuhaken.
- `Zugriff`: wie die Connection Tools anbietet.
  - `nach Effect` bietet jedes Tool der Effects an, die du bei `Effects` ankreuzt, auch Tools, die eine spätere Version ergänzt, aber nie eines mit dem Vermerk `(nur gelistet)`. So ein Tool zeigt die Liste nur an. Angeboten wird es erst, wenn du es bei `gewählte Tools` selbst anhakst.
  - `gewählte Tools` bietet genau die angehakten Tools an, und ohne Haken wird gar kein Tool angeboten.

- `Effects`: nur bei `nach Effect`. {left} und {right} wählen eine Art von Aktion, {space} kreuzt sie an: `read` (lesen), `create` (anlegen), `update` (ändern), `delete` (löschen) und `execute` (ausführen).

Wählst du ein anderes Profil, ersetzt es deine Haken. Hast du sie von Hand geändert, wirst du vorher gefragt. Die Frage nennt genau, was das Profil auswählt.

{save} prüft den Schritt und geht zur Zusammenfassung. {back} geht zurück zu Schritt 4.

Die Auswahl kannst du später im Formular der Connection ändern.

Mehr dazu: `qconnect help configuration`.

---
title: Tools, Profil und Blockieren
keywords: [Tools, Tool-Auswahl, Profil, Blockiert, Effects, Haken, Gruppen, nur gelistet, Zugriff, Profil anwenden]
---
# Tools, Profil und Blockieren

Ein **Tool** ist eine einzelne Aktion eines Services, etwa Dateien auflisten. Ein **Effect** ist, was ein Tool mit Daten tut: lesen, anlegen, ändern, löschen oder ausführen. Eine Connection bietet einem Agent nur die Tools an, die du erlaubst.

## Die Tool-Auswahl

Sie öffnet sich mit {enter} auf der Zeile `Tools` oder der Zeile `Blockiert` im Formular einer Connection. Der Titel sagt, welche. Bei `Tools` hakst du an, was die Connection anbietet. Bei `Blockiert` hakst du Tools an, die ein Agent für diese Connection auch nicht nachträglich bei dir anfordern darf. Auf Tools, die die Connection schon anbietet, wirkt das nicht.

- Tippen engt die Liste sofort ein.
- Zeilen oben haken einen ganzen Effect an: `alle`, `read` (lesen), `create` (anlegen) und so weiter, jede mit ihrer Zahl. Ein Tool mit dem Vermerk `(nur gelistet)` wird so nie angehakt. Hake es mit seinem eigenen Kästchen an.
- Die Tools stehen in Gruppen. {enter} klappt die markierte Gruppe zu oder auf.
- {space} hakt die markierte Zeile an oder ab. {info} erklärt sie.
- {save} behält die Haken in der Zeile und schließt die Auswahl.
- {back} schließt sie ohne Behalten. Hast du Haken geändert, fragt es vorher, ob du behalten, verwerfen oder weitermachen willst.

Gespeichert wird erst, wenn du das Formular selbst speicherst. Bietet die Connection ein Tool nur auf Zeit an, sagt die Spalte `AUF ZEIT`, wie lange noch. Hakst du dieses Tool an, wird es dauerhaft angeboten, und die Befristung endet. Eine Befristung setzt du in der Zeile `Auf Zeit`, siehe die Seite über Tools auf Zeit.

## Die Zeile Zugriff

`nach Effect` bietet jedes Tool der angekreuzten Effects an, auch Tools, die eine spätere Version ergänzt, aber nie eines mit dem Vermerk `(nur gelistet)`. `gewählte Tools` bietet genau die angehakten Tools an. Ohne Haken wird keines angeboten.

## Ein Profil wählen

Ein Profil ist eine Start-Auswahl von Tools. Die Zeile `Profil` zeigt `eigene`, solange die Haken zu keinem Profil passen. Wählst du ein Profil, nachdem du Haken von Hand geändert hast oder wenn die Connection schon gespeichert ist, fragt der Dialog `Profil anwenden`, ob die Haken für Zugriff und Tools ersetzt werden sollen. Er listet genau, was das Profil auswählt.

- {yes} ersetzt die Haken. Jeden Haken kannst du danach noch ändern.
- {no}, {back} und {enter} behalten deine Haken.

Ein Profil ist nur eine Vorauswahl. Gespeichert werden die Haken, und sie schränken nicht ein, was das Credential selbst beim Provider darf.

Mehr dazu: `qconnect help configuration`.

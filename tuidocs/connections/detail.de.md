---
title: Die Seitenleiste neben einer Liste
keywords: [Details, Seitenleiste, Übersicht, Roh, kopieren, markierter Eintrag]
---
# Die Seitenleiste neben einer Liste

Wo das Terminal breit genug ist, haben die Listen der Connections, Services und Credentials rechts eine Seitenleiste, die den markierten Eintrag beschreibt. {next} wechselt hinein. Sie ändert nie etwas.

## Drei Reiter

{left} und {right} wählen einen Reiter.

- `Übersicht`: das Wichtigste. Bei einer Connection sind das ihr Service mit der Adresse, ihr Credential, ihr Status, was ein Agent darüber tun darf, ihre Targets und die Beschreibung. Bei einem Service oder Credential steht hier auch, wie viele Connections es nutzen.
- `Details`: längere Listen, etwa die Targets und Tools einer Connection oder die Namen der Connections, die einen Service oder ein Credential nutzen.
- `Roh`: der Eintrag, wie er in deiner Konfigurationsdatei steht. Er enthält nie einen Secret-Wert.

Ein **Effect** ist, was ein Tool mit Daten tut, etwa lesen oder anlegen. Bei einer Connection steht unter `Tools` `alle`, wenn die Connection jedes Tool anbietet, das ihre Effects erlauben. `Auf Zeit` nennt die Tools, die sie nur bis zu einem Zeitpunkt anbietet, jedes mit der restlichen Zeit und seinem Ende. Ist es vorbei, steht das Tool hier nicht mehr. `Roh` kann es noch zeigen, weil die Datei es bis zu einem späteren Speichern behält.

## Tasten in der Seitenleiste

- {up} und {down} bewegen weiter durch die Liste, die Seitenleiste folgt also dem markierten Eintrag.
- {enter} öffnet das Formular des markierten Eintrags.
- {copy} kopiert den Text des Reiters, und {info} erklärt den markierten Eintrag.
- {back} oder {prev} geht zurück zu den Zeilen. {next} geht weiter zur Leiste über der Liste, mit Gruppe, Status, Sortierung und Suche.
- {pageup} und {pagedown} scrollen einen Text, der länger ist als die Seitenleiste.

Mehr dazu: `qconnect help configuration`.

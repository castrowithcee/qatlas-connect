---
title: Schritt 1, Provider
keywords: [Provider, Tabelle, Suche, wählen, Art des Services, in Kraft]
---
# Schritt 1, Provider

Ein Provider ist die Art des Services, den du erreichen willst, etwa Nextcloud, BookStack oder GitHub. Diese Tabelle listet alle auf. Er bestimmt, was die späteren Schritte anbieten: welche Secrets eine Anmeldung braucht, wie ein Target aussieht und welche Tools es gibt.

- Tippen engt die Tabelle sofort ein. Gesucht wird in den Namen.
- {up} und {down} bewegen. Die Spalte `IN KRAFT` kennzeichnet den, der jetzt gewählt ist.
- {info} erklärt den markierten Provider.
- {enter} übernimmt den markierten Provider. In der geführten Einrichtung öffnet es Schritt 2. In einem Formular füllt es die Zeile `Provider`, und davon abhängige Zeilen folgen.
- {back} lässt alles, wie es war. In der geführten Einrichtung bricht es sie ab und fragt vorher nach, sobald du einen Provider gewählt hast.

Im Formular eines Credentials bietet die Tabelle auch eine leere Wahl an, ein Credential ohne Provider. Es fragt dann nach jedem Secret, das ein Provider kennt.

Kommst du zu diesem Schritt zurück und wählst einen anderen Provider, beginnen die Schritte 2 bis 5 neu, weil sie anbieten, was der Provider vorgibt. Bei diesem Schritt wird nichts gespeichert.

Mehr dazu: `qconnect help configuration`.

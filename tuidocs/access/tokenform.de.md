---
title: Agent-Token anlegen
keywords: [neuer Token, anlegen, Name, Vorbilder, läuft ab, Grenzen, Datum]
---
# Agent-Token anlegen

Mit einem **Agent-Token** darf ein Agent, ein KI-Programm, das für dich arbeitet, neue, geänderte und gelöschte Connections ohne dich freigeben. Dieses Formular legt fest, wie weit das geht.

- `Name`: wofür der Token ist, etwa der Agent oder der Kunde. Erlaubt sind Buchstaben, Ziffern, `-`, `_` und `.`.
- `Vorbilder`: {enter} öffnet die Liste deiner Connections, {space} hakt eine an. Angeboten werden die, deren Credential im Tresor liegt.
- `Läuft ab`: ein Datum wie `2027-03-31`. Der Token endet mit dem Beginn dieses Tages. Leer heißt, dass er nie abläuft.

## Was ein Vorbild erlaubt

Der Agent darf eine Connection freigeben, die denselben Service und dasselbe Credential wie das Vorbild nutzt und in allem anderen nicht weiter reicht: was sie darf, ihre Tools, ihre Targets und ihre Ordner. Eine Änderung am Vorbild selbst kann er nie freigeben.

Der Token ist also so stark wie seine Vorbilder. Hakst du eine Connection an, die nur lesen darf, kann der Agent nur lesende freigeben. Hakst du eine an, die löschen darf, kann er weitere dieser Art freigeben, ohne zu fragen.

- Wähle so wenige und so enge Vorbilder, wie die Aufgabe braucht.
- Setze einen Ablauf, wenn die Aufgabe ein Ende hat.

## Tasten

- {save} legt den Token an. Vorher wird vielleicht die Passphrase gefragt. Danach öffnet sich der Token mit verborgenem Wert, und du legst ihn dorthin, wo der Agent ihn findet.
- {back} verlässt das Formular und fragt vorher nach, wenn du etwas getippt hast. Es entsteht kein Token.

Ein Token lässt sich später nicht ändern. Kopiere ihn dafür in der Liste der Tokens mit {clone} und widerrufe den alten dort mit {delete}.

Verlass das Formular, wenn der Agent eine Connection nur nutzen soll. Dafür braucht er keinen Token.

Mehr dazu: `qconnect help vault token`.

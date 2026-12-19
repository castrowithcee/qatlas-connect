---
title: Connections
keywords: [Connections, Bereich, Weg, Agent, Service, Credential, Targets, Tools, Standardwerte]
---
# Connections

Eine **Connection** ist der Weg, den ein Agent nimmt. Sie verbindet einen **Service**, das Programm, das du erreichst, mit einem **Credential**, also damit, wie du dich dort anmeldest, und sie legt fest, was ein **Agent**, ein KI-Programm, das für dich arbeitet, auf diesem Weg tun darf. Jede Connection kann eigene Grenzen haben. Eine Connection nur zum Lesen und eine, die etwas anlegen darf, können zur selben Nextcloud führen.

Der Bereich Connections enthält die Liste deiner Connections. Seine Formulare und Seiten sind:

- Die Liste mit ihrer Seitenleiste, samt leerem Zustand.
- Das Formular einer Connection, mit Targets, Pfaden, Tools und Zugriff.
- Das Ergebnis eines Tests.
- Das Umbenennen und die Umbenennungen, die der Tresor gefunden hat.
- Standardwerte, die sagen, welche Connection ein Tool nutzt, wenn keine genannt ist.

## Was ein Agent sieht

Ein Agent wählt eine Connection über ihren Namen. Er sieht Namen, Beschreibungen und erlaubte Effects deiner Connections, nie die Adresse, das Credential, die Targets oder ein Secret. Gib jeder Connection eine kurze Beschreibung, damit ein Agent sie unterscheiden kann.

Beginne mit {setup}, wenn du noch keine Connection hast. Es führt in einem Zug durch Service, Credential und Connection.

Mehr dazu: `qconnect help configuration`.

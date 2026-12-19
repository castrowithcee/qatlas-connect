---
title: Geführte Einrichtung
keywords: [geführte Einrichtung, Schritte, Assistent, erste Connection, neue Connection, Start]
---
# Geführte Einrichtung

Die geführte Einrichtung bringt dich in sechs Schritten von nichts zu einer gespeicherten Connection. Eine **Connection** verbindet einen **Service**, das Programm, das du erreichst, etwa eine Nextcloud auf deinem eigenen NAS, mit einem **Credential**, also damit, wie du dich dort anmeldest. Außerdem legt sie fest, was ein **Agent**, ein KI-Programm, das für dich arbeitet, damit tun darf.

{setup} startet sie von der Reiterzeile und von jeder Liste aus. Hast du schon Connections, wirst du zuerst gefragt, ob du leer beginnen oder eine davon kopieren willst.

## Die sechs Schritte

1. Provider: die Art des Services, etwa Nextcloud.
2. Service: einen vorhandenen nutzen oder einen neuen anlegen.
3. Credential: ein vorhandenes nutzen oder ein neues anlegen, samt Secrets.
4. Umfang: der Name der Connection, ihre Targets und eine Beschreibung.
5. Access: welche Tools ein Agent nutzen darf.
6. Zusammenfassung: was gespeichert wird, und das Speichern selbst.

## Durch die Schritte gehen

- {save} prüft den Schritt und öffnet den nächsten. Lehnt die Prüfung ab, bleibt der Schritt mit deiner Eingabe offen.
- {back} geht einen Schritt zurück und behält deine Eingabe. Im ersten Schritt bricht es die Einrichtung ab und fragt vorher nach, sobald du einen Provider gewählt hast.
- Vor dem letzten Schritt wird nichts geschrieben. Beim Abbrechen gehen alle Schritte verloren, auch getippte Secrets.

Nach dem Speichern testet {test} die neue Connection, und {back} öffnet die Connections-Liste mit ihr als Auswahl.

Mehr dazu: `qconnect help configuration`.
